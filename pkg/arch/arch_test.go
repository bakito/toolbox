package arch

import (
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDoesBinaryMatchCurrentOSArch_TestBinary(t *testing.T) {
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
		t.Skipf("unsupported OS %s", runtime.GOOS)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ok, err := DoesBinaryMatchCurrentOSArch(self)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("the running test binary must match the current OS/arch")
	}
}

func TestDoesBinaryMatchOSArch(t *testing.T) {
	dir := t.TempDir()
	tests := []struct {
		name    string
		content []byte
		goos    string
		goarch  string
		want    bool
		wantErr bool
	}{
		{
			name:    "elf amd64 on linux/amd64",
			content: elfHeader(elf.EM_X86_64, binary.LittleEndian),
			goos:    "linux",
			goarch:  "amd64",
			want:    true,
		},
		{
			name:    "elf amd64 on linux/arm64",
			content: elfHeader(elf.EM_X86_64, binary.LittleEndian),
			goos:    "linux",
			goarch:  "arm64",
			want:    false,
		},
		{
			name:    "elf arm64 on linux/arm64",
			content: elfHeader(elf.EM_AARCH64, binary.LittleEndian),
			goos:    "linux",
			goarch:  "arm64",
			want:    true,
		},
		{
			name:    "elf ppc64le",
			content: elfHeader(elf.EM_PPC64, binary.LittleEndian),
			goos:    "linux",
			goarch:  "ppc64le",
			want:    true,
		},
		{
			name:    "elf ppc64 big endian",
			content: elfHeader(elf.EM_PPC64, binary.BigEndian),
			goos:    "linux",
			goarch:  "ppc64",
			want:    true,
		},
		{
			name:    "elf unsupported machine",
			content: elfHeader(elf.EM_SPARC, binary.LittleEndian),
			goos:    "linux",
			goarch:  "amd64",
			wantErr: true,
		},
		{
			name:    "pe amd64 on windows/amd64",
			content: peHeader(pe.IMAGE_FILE_MACHINE_AMD64),
			goos:    "windows",
			goarch:  "amd64",
			want:    true,
		},
		{
			name:    "pe arm64 on windows/amd64",
			content: peHeader(pe.IMAGE_FILE_MACHINE_ARM64),
			goos:    "windows",
			goarch:  "amd64",
			want:    false,
		},
		{
			name:    "pe unsupported machine",
			content: peHeader(pe.IMAGE_FILE_MACHINE_ARMNT),
			goos:    "windows",
			goarch:  "amd64",
			wantErr: true,
		},
		{
			name:    "mach-o arm64 on darwin/arm64",
			content: machOHeader(macho.CpuArm64),
			goos:    "darwin",
			goarch:  "arm64",
			want:    true,
		},
		{
			name:    "mach-o amd64 on darwin/arm64",
			content: machOHeader(macho.CpuAmd64),
			goos:    "darwin",
			goarch:  "arm64",
			want:    false,
		},
		{name: "mach-o unsupported cpu", content: machOHeader(macho.CpuPpc64), goos: "darwin", goarch: "arm64", wantErr: true},
		{
			name:    "mach-o universal contains arm64",
			content: fatHeader(macho.CpuAmd64, macho.CpuArm64),
			goos:    "darwin",
			goarch:  "arm64",
			want:    true,
		},
		{
			name:    "mach-o universal without arm64",
			content: fatHeader(macho.CpuAmd64),
			goos:    "darwin",
			goarch:  "arm64",
			want:    false,
		},
		{
			name:    "elf on windows",
			content: elfHeader(elf.EM_X86_64, binary.LittleEndian),
			goos:    "windows",
			goarch:  "amd64",
			wantErr: true,
		},
		{name: "script on linux", content: []byte("#!/bin/sh\necho hello\n"), goos: "linux", goarch: "amd64", wantErr: true},
		{name: "script on darwin", content: []byte("#!/bin/sh\necho hello\n"), goos: "darwin", goarch: "amd64", wantErr: true},
		{
			name:    "unsupported os",
			content: elfHeader(elf.EM_X86_64, binary.LittleEndian),
			goos:    "plan9",
			goarch:  "amd64",
			wantErr: true,
		},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := filepath.Join(dir, "bin"+string(rune('a'+i)))
			if err := os.WriteFile(p, tt.content, 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := DoesBinaryMatchOSArch(p, tt.goos, tt.goarch)
			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tt.wantErr)
			}
			if got != tt.want {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}

func TestDoesBinaryMatchOSArch_MissingFile(t *testing.T) {
	if _, err := DoesBinaryMatchOSArch(filepath.Join(t.TempDir(), "missing"), "linux", "amd64"); err == nil {
		t.Error("expected error for missing file")
	}
}

// elfHeader returns a minimal 64-bit ELF header without program or section headers.
func elfHeader(machine elf.Machine, bo binary.ByteOrder) []byte {
	b := make([]byte, 64)
	copy(b, elf.ELFMAG)
	b[elf.EI_CLASS] = byte(elf.ELFCLASS64)
	if bo == binary.BigEndian {
		b[elf.EI_DATA] = byte(elf.ELFDATA2MSB)
	} else {
		b[elf.EI_DATA] = byte(elf.ELFDATA2LSB)
	}
	b[elf.EI_VERSION] = byte(elf.EV_CURRENT)
	bo.PutUint16(b[16:], uint16(elf.ET_EXEC))
	bo.PutUint16(b[18:], uint16(machine))
	bo.PutUint32(b[20:], uint32(elf.EV_CURRENT))
	bo.PutUint16(b[52:], 64) // e_ehsize
	bo.PutUint16(b[54:], 56) // e_phentsize
	bo.PutUint16(b[58:], 64) // e_shentsize
	return b
}

// peHeader returns a minimal PE file: DOS header, PE signature and a COFF file header.
func peHeader(machine uint16) []byte {
	b := make([]byte, 512) // padded, the parser reads beyond the headers
	copy(b, "MZ")
	binary.LittleEndian.PutUint32(b[0x3c:], 64)
	copy(b[64:], "PE\x00\x00")
	binary.LittleEndian.PutUint16(b[68:], machine)
	return b
}

// machOHeader returns a minimal 64-bit Mach-O header without load commands.
func machOHeader(cpu macho.Cpu) []byte {
	b := make([]byte, 32)
	binary.LittleEndian.PutUint32(b[0:], macho.Magic64)
	binary.LittleEndian.PutUint32(b[4:], uint32(cpu))
	binary.LittleEndian.PutUint32(b[12:], uint32(macho.TypeExec))
	return b
}

// fatHeader returns a universal Mach-O binary containing one minimal thin binary per cpu.
func fatHeader(cpus ...macho.Cpu) []byte {
	const align = 12 // 4096
	offset := uint32(1 << align)
	b := make([]byte, 8+20*len(cpus))
	binary.BigEndian.PutUint32(b[0:], macho.MagicFat)
	binary.BigEndian.PutUint32(b[4:], uint32(len(cpus)))
	var bodies []byte
	for i, cpu := range cpus {
		thin := machOHeader(cpu)
		e := b[8+20*i:]
		binary.BigEndian.PutUint32(e[0:], uint32(cpu))
		binary.BigEndian.PutUint32(e[8:], offset+uint32(i)*(1<<align))
		binary.BigEndian.PutUint32(e[12:], uint32(len(thin)))
		binary.BigEndian.PutUint32(e[16:], align)
		page := make([]byte, 1<<align)
		copy(page, thin)
		bodies = append(bodies, page...)
	}
	out := make([]byte, int(offset)+len(bodies))
	copy(out, b)
	copy(out[offset:], bodies)
	return out
}
