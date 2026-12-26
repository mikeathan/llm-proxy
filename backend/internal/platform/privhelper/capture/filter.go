package capture

// The pieces the fixed packet filter of capture_host (filter_host.go) is built from: a classic BPF program made of constants, so it can be read
// and is the same on every run; no caller's text reaches it. The kernel runs it on each frame before the program sees the frame. The pieces are
// portable on purpose: a test runs the filter on any host with a small interpreter, and only the Linux file sends it to the kernel.

// filterInstruction is one classic BPF instruction, in the shape the kernel takes.
type filterInstruction struct {
	Code uint16
	Jt   uint8
	Jf   uint8
	K    uint32
}

// The opcodes used (linux/filter.h).
const (
	opLdbAbs = 0x30 // A = byte at packet[k]
	opTxa    = 0x87 // A = X
	opAddK   = 0x04 // A = A + k
	opRetA   = 0x16 // return A (the length to keep, computed)
	opTax    = 0x07 // X = A
	opAddX   = 0x0c // A = A + X
	opRshK   = 0x74 // A = A >> k
	opSt     = 0x02 // scratch[k] = A
	opLdxMem = 0x61 // X = scratch[k]
	opLdLen  = 0x80 // A = the length of the whole frame (not the kept length)
	opLdbInd = 0x50 // A = byte at packet[X+k]
	opJgeX   = 0x3d // jump if A >= X
	opLdwAbs = 0x20 // A = 32-bit word at packet[k]; with k = ancRandom, a random number (the host filter's sampling)
	opLdhAbs = 0x28 // A = 16-bit word at packet[k]
	opLdhInd = 0x48 // A = 16-bit word at packet[X+k]
	opLdxMsh = 0xb1 // X = 4 * (packet[k] & 0xf): the IPv4 header length
	opJeq    = 0x15
	opAndK   = 0x54 // A = A & k
	opJset   = 0x45
	opRet    = 0x06
)

const (
	etherTypeARP  = 0x0806
	etherTypeIPv4 = 0x0800
	etherTypeIPv6 = 0x86dd
	protoICMP     = 1
	protoTCP      = 6
	protoUDP      = 17
	protoICMPv6   = 58
	fragmentBits  = 0x1fff // fragment offset: a non-zero offset is not the first fragment, which holds the UDP header
	offEtherType  = 12
	offIPv4Header = 14
	offIPv4Proto  = 23
	offIPv4Frag   = 20
	offIPv6Next   = 20
	// ancRandom is the kernel's ancillary load of a random 32-bit number (SKF_AD_OFF + SKF_AD_RANDOM in linux/filter.h).
	ancRandom = 0xfffff000 + 56
)

// step is one instruction with named jump targets; assemble resolves them to offsets. BPF jumps only forward.
type step struct {
	code   uint16
	k      uint32
	jt, jf string
	label  string
}

func assemble(prog []step) []filterInstruction {
	at := map[string]int{}
	for i, s := range prog {
		if s.label != "" {
			at[s.label] = i
		}
	}
	out := make([]filterInstruction, len(prog))
	for i, s := range prog {
		jump := func(label string) uint8 {
			if label == "" {
				return 0
			}
			to, ok := at[label]
			if !ok || to <= i || to-i-1 > 255 {
				panic("capture filter: bad jump to " + label) // a programming error, caught by the first test run
			}
			return uint8(to - i - 1)
		}
		out[i] = filterInstruction{Code: s.code, K: s.k, Jt: jump(s.jt), Jf: jump(s.jf)}
	}
	return out
}
