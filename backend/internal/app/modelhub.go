package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"llm-proxy/internal/core/modelhub"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/metrics"
	"llm-proxy/internal/platform/persistence"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

// How much of the main memory a model may take: the rest is the system's and the other programs'. On a Mac the graphics processor uses
// the main memory itself, about three quarters of it by default.
const (
	ramShare      = 0.85
	unifiedShare  = 0.75
	bytesPerMB    = 1 << 20
	unifiedMemory = runtime.GOOS == "darwin"
)

// modelHubServices are the parts of Models, Find models: the search and the downloads into the model folder.
type modelHubServices struct {
	catalog   *modelhub.Catalog
	account   *modelhub.Account
	downloads *modelhub.Downloads
}

// wireModelHub builds them. Requests go through the guarded client, so the network guardrails and the blocked-domain list apply.
func (s *AppServices) wireModelHub(dataMgr *storage.DataManager) {
	guarded := tools.NewNetworkTools(func(context.Context) models.NetworkGuardrailsConfig { return networkPolicy(dataMgr) }, s.logger)
	token := hubToken{app: s.AppCtx}
	opener := hubOpener{net: guarded, token: token.Token}
	catalog := modelhub.NewCatalog(opener)
	downloads := modelhub.NewDownloads(catalog, persistence.NewModelDownloadStore(s.AppCtx.RootDir()), s.modelDir)
	downloads.LimitTo(s.downloadLimit)
	s.AppCtx.AfterFactoryReset("The list of model downloads", downloads.Clear)
	s.modelHub = &modelHubServices{catalog: catalog, account: modelhub.NewAccount(opener, token), downloads: downloads}
}

// close stops a running download; what has arrived is kept and can be resumed. Safe on services built without the hub.
func (h *modelHubServices) close() {
	if h != nil {
		h.downloads.Close()
	}
}

func (s *AppServices) modelDir() string { return s.AppCtx.GetSettings().Local.ModelDir }

// downloadLimit is how many bytes a second a model download may take; 0 is no limit.
func (s *AppServices) downloadLimit() int64 {
	if s.AppCtx.GetSettings().Local.DownloadFullSpeed {
		return 0
	}
	return modelhub.GentleBytesPerSecond
}

func (s *AppServices) setDownloadGentle(gentle bool) error {
	return s.AppCtx.UpdateSettings(func(set *models.UserSettings) { set.Local.DownloadFullSpeed = !gentle })
}

func (s *AppServices) modelHubHandlers() *handlers.ModelHubHandlers {
	account := ""
	if u, err := user.Current(); err == nil {
		account = u.Username
	}
	return handlers.NewModelHubHandlers(handlers.ModelHubDeps{
		Catalog: s.modelHub.catalog, Downloads: s.modelHub.downloads, Hub: s.modelHub.account, Account: account,
		InUse: func(path string) bool { return modelFileInUse(s.AppCtx.Models(), path) },
		Limit: s.downloadLimit, SetGentle: s.setDownloadGentle,
		Folder: func() modelhub.Folder { return modelhub.LookAtFolder(s.modelDir()) },
		Memory: func() modelhub.Memory { return modelMemory(s.AppCtx.MetricsSnapshot(), unifiedMemory) },
	})
}

// modelFileInUse reports whether a model runs from the file: as its own file, or as a part its arguments name (--mmproj).
func modelFileInUse(list []models.ModelConfig, path string) bool {
	return slices.ContainsFunc(list, func(m models.ModelConfig) bool {
		own := m.Path == path || (m.Path == "" && m.Filename != "" && filepath.Base(m.Filename) == filepath.Base(path))
		return own || slices.ContainsFunc(m.Args, func(arg string) bool { return strings.Contains(arg, path) })
	})
}

// modelMemory is what a model can be held in on this computer. The totals count, not what is free now: another model may be running.
func modelMemory(m metrics.MetricsSnapshot, unified bool) modelhub.Memory {
	if !m.MemKnown {
		return modelhub.Memory{}
	}
	ram, gpu := m.MemTotalMB*bytesPerMB, m.GPUMemoryTotalMB*bytesPerMB
	if unified {
		return modelhub.Memory{GPUBytes: int64(ram * unifiedShare), SharedBytes: int64(ram * ramShare)}
	}
	return modelhub.Memory{GPUBytes: int64(gpu), SharedBytes: int64(gpu + ram*ramShare)}
}

// hubOpener is the guarded client in the model hub's words.
type hubOpener struct {
	net   *tools.NetworkTools
	token func() string
}

func (o hubOpener) SignedIn() bool { return o.token() != "" }

// bearer is the header that carries the token. It goes only to the hub's own address, the one the model hub ever asks for; the download
// servers it leads to are other hosts and do not get it.
func bearer(token string) map[string]string {
	if token == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + token}
}

func (o hubOpener) Open(ctx context.Context, url string) (*http.Response, error) {
	return o.OpenAs(ctx, url, o.token())
}

func (o hubOpener) OpenAs(ctx context.Context, url, token string) (*http.Response, error) {
	resp, err := o.net.OpenWith(ctx, url, "", bearer(token))
	return resp, hubError(err)
}

func (o hubOpener) OpenFrom(ctx context.Context, url string, offset int64) (*http.Response, error) {
	resp, err := o.net.OpenFrom(ctx, url, offset, bearer(o.token()))
	return resp, hubError(err)
}

// The access token lives in the encrypted secrets store. It is saved, used and deleted, never answered back.
const (
	hubSecretCategory = "modelhub"
	hubSecretName     = "huggingface"
)

type hubToken struct{ app *AppContext }

func (k hubToken) Token() string { return k.app.Secrets().GetSecret(hubSecretCategory, hubSecretName) }
func (k hubToken) SetToken(token string) error {
	return k.app.Secrets().SetSecret(hubSecretCategory, hubSecretName, token)
}
func (k hubToken) ClearToken() error {
	return k.app.Secrets().DeleteSecret(hubSecretCategory, hubSecretName)
}

func hubError(err error) error {
	var status *tools.StatusError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &status):
		return &modelhub.StatusError{Code: status.Code}
	case errors.Is(err, tools.ErrNetworkDisabled), errors.Is(err, tools.ErrInternetBlocked), errors.Is(err, tools.ErrGuardRefused):
		return fmt.Errorf("%w: %w", modelhub.ErrBlocked, err)
	}
	return err
}
