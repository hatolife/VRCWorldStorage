// Generates the native Windows icon, DPI manifest and version metadata. This
// tool runs on the build host only. Neither it nor its dependencies ship.
package main

import (
	"image"
	"image/color"
	"image/draw"
	"os"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
	"golang.org/x/image/vector"
)

func must(e error) {
	if e != nil {
		panic(e)
	}
}
func main() {
	if len(os.Args) != 3 {
		panic("usage: windows-resource OUTPUT VERSION")
	}
	const scale = 12
	const n = 48 * scale
	im := image.NewRGBA(image.Rect(0, 0, n, n))
	polygon := func(c color.RGBA, points ...float32) {
		r := vector.NewRasterizer(n, n)
		r.MoveTo(points[0]*scale, points[1]*scale)
		for i := 2; i < len(points); i += 2 {
			r.LineTo(points[i]*scale, points[i+1]*scale)
		}
		r.ClosePath()
		r.DrawOp = draw.Over
		r.Draw(im, im.Bounds(), image.NewUniform(c), image.Point{})
	}
	// Coordinates match the standalone vector mark in the app.
	polygon(color.RGBA{117, 239, 218, 255}, 24, 2, 46, 14, 24, 26, 2, 14)
	polygon(color.RGBA{51, 188, 181, 255}, 2, 20, 24, 32, 46, 20, 46, 27, 24, 39, 2, 27)
	polygon(color.RGBA{80, 149, 219, 255}, 2, 32, 24, 44, 46, 32, 46, 35, 24, 47, 2, 35)
	polygon(color.RGBA{17, 60, 76, 255}, 13, 15, 20, 10, 26, 14, 31, 11, 36, 15, 24, 21)
	logo, e := winres.NewIconFromResizedImage(im, []int{16, 20, 24, 32, 40, 48, 64, 128, 256})
	must(e)
	var resources winres.ResourceSet
	must(resources.SetIcon(winres.ID(1), logo))
	v := [4]uint16{0, 0, 1, 0}
	resources.SetManifest(winres.AppManifest{
		Identity: winres.AssemblyIdentity{Name: "VRCWorldStorage", Version: v}, Description: "VRCWorldStorage",
		Compatibility: winres.Win10AndAbove, DPIAwareness: winres.DPIPerMonitorV2,
		UseCommonControlsV6: true, LongPathAware: true, ExecutionLevel: winres.AsInvoker,
	})
	info := version.Info{FileVersion: v, ProductVersion: v}
	info.Flags.Prerelease = true
	for _, lang := range []uint16{0x409, 0x411} {
		for k, val := range map[string]string{version.ProductName: "VRCWorldStorage", version.FileDescription: "VRCWorldStorage", version.OriginalFilename: "VRCWorldStorage.exe", version.FileVersion: os.Args[2], version.ProductVersion: "v0.0.1"} {
			must(info.Set(lang, k, val))
		}
	}
	resources.SetVersionInfo(info)
	f, e := os.OpenFile(os.Args[1], os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	must(e)
	must(resources.WriteObject(f, winres.ArchAMD64))
	must(f.Close())
}
