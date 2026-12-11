package space

import (
	"context"
	"errors"
	"testing"

	"e-drive/internal/domain"
)

func TestValidateFilenameWindowsNames(t *testing.T) {
	for _, n := range []string{"CON", "con", "con.txt", "Nul.tar.gz", "AUX", "prn.md", "COM1", "lpt9.txt", "com5 .txt", "name.", "name ", "a b."} {
		if err := ValidateFilename(n); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("ValidateFilename(%q) = %v, want ErrInvalid", n, err)
		}
	}
	for _, n := range []string{"console.txt", "com10", "COM0", "lpt", "aux1", "my con.txt", "a.b", ".bashrc", "conf"} {
		if err := ValidateFilename(n); err != nil {
			t.Errorf("ValidateFilename(%q) = %v, want nil", n, err)
		}
	}
}

func TestVaultFolderIsNotReadable(t *testing.T) {
	s := New(Config{})
	ctx := context.Background()
	for _, p := range []string{".vault", ".vault/x.bin", "a/.vault/x"} {
		if _, err := s.OpenFile(ctx, "sp", p); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("OpenFile(%q) = %v, want ErrInvalid", p, err)
		}
		if _, err := s.ListNodes(ctx, "sp", p); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("ListNodes(%q) = %v, want ErrInvalid", p, err)
		}
		if _, err := s.Browse(ctx, "sp", p); !errors.Is(err, domain.ErrInvalid) {
			t.Errorf("Browse(%q) = %v, want ErrInvalid", p, err)
		}
	}
}
