package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func main() {
	out := flag.String("out", "", "output .syso path")
	versionText := flag.String("version", "1.0.0", "file and product version")
	productName := flag.String("product-name", "", "Windows product name")
	companyName := flag.String("company-name", "", "Windows company name")
	description := flag.String("description", "", "Windows file description")
	copyright := flag.String("copyright", "", "Windows legal copyright")
	comments := flag.String("comments", "", "Windows comments")
	iconPath := flag.String("icon", "", "optional .ico file")
	manifestPath := flag.String("manifest", "", "optional application manifest XML")
	arch := flag.String("arch", "amd64", "target architecture")
	flag.Parse()

	if strings.TrimSpace(*out) == "" {
		fatal("-out is required")
	}
	numbers, err := parseVersion(*versionText)
	if err != nil {
		fatal(err.Error())
	}

	rs := winres.ResourceSet{}
	vi := version.Info{
		FileVersion:    numbers,
		ProductVersion: numbers,
	}
	for lang, values := range map[uint16]map[string]string{
		version.LangNeutral: {
			version.ProductName:     *productName,
			version.CompanyName:     *companyName,
			version.FileDescription: *description,
			version.FileVersion:     *versionText,
			version.ProductVersion:  *versionText,
			version.LegalCopyright:  *copyright,
			version.Comments:        *comments,
		},
		0x0804: {
			version.ProductName:     *productName,
			version.CompanyName:     *companyName,
			version.FileDescription: *description,
			version.FileVersion:     *versionText,
			version.ProductVersion:  *versionText,
			version.LegalCopyright:  *copyright,
			version.Comments:        *comments,
		},
	} {
		for key, value := range values {
			if value == "" {
				continue
			}
			if err := vi.Set(lang, key, value); err != nil {
				fatal(err.Error())
			}
		}
	}
	rs.SetVersionInfo(vi)
	if *iconPath != "" {
		iconFile, err := os.Open(*iconPath)
		if err != nil {
			fatal("open icon: " + err.Error())
		}
		icon, err := winres.LoadICO(iconFile)
		_ = iconFile.Close()
		if err != nil {
			fatal("load icon: " + err.Error())
		}
		if err := rs.SetIcon(winres.RT_ICON, icon); err != nil {
			fatal("set icon: " + err.Error())
		}
	}
	if *manifestPath != "" {
		manifestData, err := os.ReadFile(*manifestPath)
		if err != nil {
			fatal("read manifest: " + err.Error())
		}
		manifest, err := winres.AppManifestFromXML(manifestData)
		if err != nil {
			fatal("parse manifest: " + err.Error())
		}
		rs.SetManifest(manifest)
	}

	targetArch, ok := map[string]winres.Arch{
		"amd64": winres.ArchAMD64,
		"arm64": winres.ArchARM64,
		"386":   winres.ArchI386,
	}[strings.ToLower(*arch)]
	if !ok {
		fatal("unsupported architecture: " + *arch)
	}

	dir := filepath.Dir(*out)
	if err := os.MkdirAll(dir, 0755); err != nil {
		fatal(err.Error())
	}
	f, err := os.CreateTemp(dir, ".winres-*")
	if err != nil {
		fatal(err.Error())
	}
	tmpPath := f.Name()
	cleanupTmp := true
	defer func() {
		if cleanupTmp {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := rs.WriteObject(f, targetArch); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		fatal(err.Error())
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmpPath)
		fatal(err.Error())
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		fatal(err.Error())
	}
	if err := os.Rename(tmpPath, *out); err != nil {
		_ = os.Remove(tmpPath)
		fatal(err.Error())
	}
	cleanupTmp = false
	fmt.Println("wrote", *out)
}

func parseVersion(text string) ([4]uint16, error) {
	var out [4]uint16
	parts := strings.Split(strings.TrimPrefix(strings.TrimSpace(text), "v"), ".")
	if len(parts) != 3 && len(parts) != 4 {
		return out, fmt.Errorf("version must be major.minor.patch or major.minor.patch.build")
	}
	for i, part := range parts {
		n, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return out, fmt.Errorf("invalid version segment %q", part)
		}
		out[i] = uint16(n)
	}
	return out, nil
}

func fatal(message string) {
	fmt.Fprintln(os.Stderr, "winresgen:", message)
	os.Exit(1)
}
