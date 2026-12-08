import sys, pefile
from capstone import Cs, CS_ARCH_X86, CS_MODE_64
exe=sys.argv[1]; lo=int(sys.argv[2],16); hi=int(sys.argv[3],16)
pe=pefile.PE(exe,fast_load=True); base=pe.OPTIONAL_HEADER.ImageBase
for s in pe.sections:
    if s.Name.rstrip(b"\x00")==b".text": tva,td=base+s.VirtualAddress,s.get_data()
off=lo-tva; md=Cs(CS_ARCH_X86,CS_MODE_64)
for ins in md.disasm(td[off:off+(hi-lo)], lo):
    print(f"0x{ins.address:x}: {ins.mnemonic} {ins.op_str}")
