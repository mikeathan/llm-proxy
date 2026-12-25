package wire

// CaptureStop is why a window ended.
type CaptureStop uint8

// The reasons. Everything but StopWindow and StopFrameCap means no frame was read.
const (
	// StopWindow: the time was up.
	StopWindow CaptureStop = iota
	// StopFrameCap: the frame limit was reached before the time.
	StopFrameCap
	// StopNoInterface: the interface does not exist.
	StopNoInterface
	// StopInterfaceDown: the interface exists and is not up.
	StopInterfaceDown
	// StopSocketError: the packet socket could not be opened, filtered or bound.
	StopSocketError
	// StopUnsupported: this host has no packet socket (not Linux).
	StopUnsupported
	// StopCut is not written by the helper: the decoder reports it when the output ended without a trailer (the run was cut).
	StopCut
)
