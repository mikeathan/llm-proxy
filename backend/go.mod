module llm-proxy

go 1.26.12

require (
	github.com/evanw/esbuild v0.28.2
	github.com/fsnotify/fsnotify v1.10.1
	github.com/gpustack/gguf-parser-go v0.31.1
	github.com/joho/godotenv v1.5.1
	github.com/mattn/go-sqlite3 v1.14.55
	github.com/robfig/cron/v3 v3.0.1
	github.com/shirou/gopsutil/v3 v3.24.5
	golang.org/x/crypto v0.62.0
	golang.org/x/sync v0.25.0
	golang.org/x/sys v0.51.0
	modernc.org/sqlite v1.64.0
	mvdan.cc/sh/v3 v3.15.0
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/go-ole/go-ole v1.2.6 // indirect
	github.com/google/jsonschema-go v0.4.2 // indirect
	github.com/henvic/httpretty v0.1.4 // indirect
	github.com/json-iterator/go v1.1.12 // indirect
	github.com/lufia/plan9stats v0.0.0-20211012122336-39d0f177ccd0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/modern-go/concurrent v0.0.0-20180306012644-bacd9c7ef1dd // indirect
	github.com/modern-go/reflect2 v1.0.2 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/power-devops/perfstat v0.0.0-20210106213030-5aafc221ea8c // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/santhosh-tekuri/jsonschema/v6 v6.0.2 // indirect
	github.com/shoenig/go-m1cpu v0.1.6 // indirect
	github.com/smallnest/ringbuffer v0.0.0-20241116012123-461381446e3d // indirect
	github.com/tklauser/go-sysconf v0.3.12 // indirect
	github.com/tklauser/numcpus v0.6.1 // indirect
	github.com/yusufpapurcu/wmi v1.2.4 // indirect
	golang.org/x/exp v0.0.0-20241108190413-2d47ceb2692f // indirect
	golang.org/x/mod v0.43.0 // indirect
	golang.org/x/text v0.45.0 // indirect
	golang.org/x/time v0.14.0 // indirect
	golang.org/x/tools v0.53.0 // indirect
	gonum.org/v1/gonum v0.15.1 // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

require (
	github.com/google/uuid v1.6.0
	github.com/mark3labs/mcp-go v1.10.0
	github.com/spf13/cast v1.7.1 // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	gopkg.in/yaml.v3 v3.0.1
	llm-proxy-stacks/agents v0.0.0
	llm-proxy-stacks/network v0.0.0
	llm-proxy-stacks/newsroom v0.0.0
	llm-proxy-stacks/places v0.0.0
	llm-proxy-stacks/radio v0.0.0
	llm-proxy-stacks/reminders v0.0.0
	llm-proxy-stacks/sdk v0.0.0
)

replace llm-proxy-stacks/sdk => ../stacks/sdk

replace llm-proxy-stacks/agents => ../stacks/agents

replace llm-proxy-stacks/network => ../stacks/network

replace llm-proxy-stacks/newsroom => ../stacks/newsroom

replace llm-proxy-stacks/places => ../stacks/places

replace llm-proxy-stacks/radio => ../stacks/radio

replace llm-proxy-stacks/reminders => ../stacks/reminders
