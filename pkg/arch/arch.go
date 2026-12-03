// Package arch provides architecture specific functions
package arch

import (
	"debug/elf"
	"debug/macho"
	"debug/pe"
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"runtime"

	"github.com/bakito/toolbox/pkg/quietly"
)

// DoesBinaryMatchCurrentOSArch checks if the given binary can be executed on the current OS and architecture.
func DoesBinaryMatchCurrentOSArch(fileName string) (bool, error) {
	return DoesBinaryMatchOSArch(fileName, runtime.GOOS, runtime.GOARCH)
}

// DoesBinaryMatchOSArch checks if the given binary can be executed on the given OS and architecture.
func DoesBinaryMatchOSArch(fileName, goos, goarch string) (bool, error) {
	file, err := os.Open(fileName)
	if err != nil {
		return false, fmt.Errorf("error opening file: %w", err)
	}
	defer quietly.Close(file)

	switch goos {
	case "windows":
		return checkPEFileArch(file, goarch)
	case "linux":
		return checkELFFileArch(file, goarch)
	case "darwin":
		return checkMachOFileArch(file, goarch)
	default:
		return false, fmt.Errorf("unsupported OS: %s", goos)
	}
}

func checkPEFileArch(file io.ReaderAt, currentArch string) (bool, error) {
	peFile, err := pe.NewFile(file)
	if err != nil {
		return false, fmt.Errorf("error opening PE file: %w", err)
	}
	defer quietly.Close(peFile)

	var arch string
	switch peFile.Machine {
	case pe.IMAGE_FILE_MACHINE_I386:
		arch = "386"
	case pe.IMAGE_FILE_MACHINE_AMD64:
		arch = "amd64"
	case pe.IMAGE_FILE_MACHINE_ARM64:
		arch = "arm64"
	default:
		return false, fmt.Errorf("unsupported architecture in PE file: %v", peFile.Machine)
	}

	return arch == currentArch, nil
}

func checkELFFileArch(file io.ReaderAt, currentArch string) (bool, error) {
	elfFile, err := elf.NewFile(file)
	if err != nil {
		return false, fmt.Errorf("error opening ELF file: %w", err)
	}
	defer quietly.Close(elfFile)

	var arch string
	switch elfFile.Machine {
	case elf.EM_386:
		arch = "386"
	case elf.EM_X86_64:
		arch = "amd64"
	case elf.EM_AARCH64:
		arch = "arm64"
	case elf.EM_ARM:
		arch = "arm"
	case elf.EM_LOONGARCH:
		arch = "loong64"
	case elf.EM_PPC64:
		arch = "ppc64"
		if elfFile.ByteOrder == binary.LittleEndian {
			arch = "ppc64le"
		}
	case elf.EM_S390:
		arch = "s390x"
	case elf.EM_RISCV:
		arch = "riscv64"
	default:
		return false, fmt.Errorf("unsupported architecture in ELF file: %v", elfFile.Machine)
	}

	return arch == currentArch, nil
}

func checkMachOFileArch(file io.ReaderAt, currentArch string) (bool, error) {
	// universal binaries contain multiple architectures
	if fat, err := macho.NewFatFile(file); err == nil {
		defer quietly.Close(fat)
		for _, a := range fat.Arches {
			if machOArch(a.Cpu) == currentArch {
				return true, nil
			}
		}
		return false, nil
	}

	machoFile, err := macho.NewFile(file)
	if err != nil {
		return false, fmt.Errorf("error opening Mach-O file: %w", err)
	}
	defer quietly.Close(machoFile)

	arch := machOArch(machoFile.Cpu)
	if arch == "" {
		return false, fmt.Errorf("unsupported architecture in Mach-O file: %v", machoFile.Cpu)
	}
	return arch == currentArch, nil
}

func machOArch(cpu macho.Cpu) string {
	switch cpu {
	case macho.CpuAmd64:
		return "amd64"
	case macho.CpuArm64:
		return "arm64"
	case macho.Cpu386:
		return "386"
	default:
		return ""
	}
}
