package capture

import (
	"encoding/binary"
)

// runFilter is a classic BPF interpreter for the opcodes the filter uses, so the program is tested on every host, not only where the kernel can
// load it. It returns the length the program accepts (0 rejects). A load past the end of the frame rejects, as in the kernel.
func runFilter(prog []filterInstruction, pkt []byte) uint32 {
	return runFilterWith(prog, pkt, 0)
}

// runFilterWith is runFilter with the number the kernel's random ancillary load would answer, so a sampling filter is tested for each draw.
func runFilterWith(prog []filterInstruction, pkt []byte, random uint32) uint32 {
	var a, x uint32
	var mem [16]uint32
	pc := 0
	u16 := func(off uint32) (uint32, bool) {
		if int(off)+2 > len(pkt) {
			return 0, false
		}
		return uint32(binary.BigEndian.Uint16(pkt[off:])), true
	}
	for steps := 0; steps < 1000 && pc < len(prog); steps++ {
		in := prog[pc]
		pc++
		var ok = true
		switch in.Code {
		case opLdwAbs:
			if in.K != ancRandom {
				panic("this interpreter loads only the random ancillary word")
			}
			a = random
		case opAndK:
			a &= in.K
		case opTxa:
			a = x
		case opAddK:
			a += in.K
		case opRetA:
			return a
		case opTax:
			x = a
		case opAddX:
			a += x
		case opRshK:
			a >>= in.K
		case opSt:
			mem[in.K] = a
		case opLdxMem:
			x = mem[in.K]
		case opLdLen:
			a = uint32(len(pkt)) // the whole frame's length, as the kernel's length load answers
		case opLdbInd:
			if int(x+in.K) >= len(pkt) {
				return 0 // a load past the end of the frame ends the program with a drop, as in the kernel
			}
			a = uint32(pkt[x+in.K])
		case opLdbAbs:
			if int(in.K) >= len(pkt) {
				return 0
			}
			a = uint32(pkt[in.K])
		case opLdhAbs:
			if a, ok = u16(in.K); !ok {
				return 0
			}
		case opLdhInd:
			if a, ok = u16(x + in.K); !ok {
				return 0
			}
		case opLdxMsh:
			if int(in.K) >= len(pkt) {
				return 0
			}
			x = 4 * uint32(pkt[in.K]&0xf)
		case opJeq, opJset, opJgeX:
			cond := map[uint16]bool{opJeq: a == in.K, opJset: a&in.K != 0, opJgeX: a >= x}[in.Code]
			if cond {
				pc += int(in.Jt)
			} else {
				pc += int(in.Jf)
			}
		case opRet:
			return in.K
		default:
			panic("unknown opcode")
		}
	}
	return 0
}

func eth(et uint16, rest ...byte) []byte {
	f := make([]byte, 14)
	binary.BigEndian.PutUint16(f[12:], et)
	return append(f, rest...)
}
