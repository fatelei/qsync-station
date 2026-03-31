package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

func main() {
	size := 1024
	img := image.NewRGBA(image.Rect(0, 0, size, size))

	// Create gradient background - blue to purple
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// Gradient from top-left to bottom-right
			ratio := float64(x+y) / float64(size*2)
			r := uint8(59 + (99-59)*ratio)   // Deep blue to purple
			g := uint8(130 + (102-130)*ratio)
			b := uint8(246 + (168-246)*ratio)
			img.Set(x, y, color.RGBA{r, g, b, 255})
		}
	}

	// Draw rounded corners
	corner := 180
	for y := 0; y < corner; y++ {
		for x := 0; x < corner; x++ {
			if (x-corner)*(x-corner)+(y-corner)*(y-corner) > corner*corner {
				img.Set(x, y, color.RGBA{0, 0, 0, 0})
				img.Set(size-1-x, y, color.RGBA{0, 0, 0, 0})
				img.Set(x, size-1-y, color.RGBA{0, 0, 0, 0})
				img.Set(size-1-x, size-1-y, color.RGBA{0, 0, 0, 0})
			}
		}
	}

	centerX, centerY := size/2, size/2

	// Draw folder icon
	folderW, folderH := 560, 400
	folderX := centerX - folderW/2
	folderY := centerY - folderH/2 - 30

	// Folder back (slightly darker)
	for y := folderY; y < folderY+folderH; y++ {
		for x := folderX; x < folderX+folderW; x++ {
			if x >= 0 && x < size && y >= 0 && y < size {
				img.Set(x, y, color.RGBA{255, 255, 255, 200})
			}
		}
	}

	// Folder tab
	tabW, tabH := 180, 70
	tabX := folderX + 40
	tabY := folderY - 30
	for y := tabY; y < tabY+tabH; y++ {
		for x := tabX; x < tabX+tabW; x++ {
			if x >= 0 && x < size && y >= 0 && y < size {
				img.Set(x, y, color.RGBA{255, 255, 255, 220})
			}
		}
	}

	// Draw "Q" letter - larger and more prominent
	qRadius := 140
	qX, qY := centerX, centerY + 20

	// Q circle outline
	for angle := 0.0; angle < 2*math.Pi; angle += 0.01 {
		for thickness := 0; thickness < 12; thickness++ {
			ox := qX + int((float64(qRadius)+float64(thickness))*math.Cos(angle))
			oy := qY + int((float64(qRadius)+float64(thickness))*math.Sin(angle))
			if ox >= 0 && ox < size && oy >= 0 && oy < size {
				img.Set(ox, oy, color.RGBA{26, 95, 180, 255})
			}
		}
	}

	// Q tail
	tailStartX := qX + qRadius + 10
	tailStartY := qY + qRadius - 30
	for i := 0; i < 50; i++ {
		for thickness := 0; thickness < 12; thickness++ {
			tx := tailStartX + i + thickness/2
			ty := tailStartY + i*2/3 + thickness
			if tx >= 0 && tx < size && ty >= 0 && ty < size {
				img.Set(tx, ty, color.RGBA{26, 95, 180, 255})
			}
		}
	}

	// Draw cloud/sync icon in corner
	cloudX := size - 220
	cloudY := 180
	cloudRadius := 80

	// Simple cloud shape with circles
	for dy := -cloudRadius/2; dy <= cloudRadius/2; dy++ {
		for dx := -cloudRadius; dx <= cloudRadius; dx++ {
			dist := dx*dx + dy*dy
			if dist <= cloudRadius*cloudRadius {
				cx := cloudX + dx
				cy := cloudY + dy
				if cx >= 0 && cx < size && cy >= 0 && cy < size {
					// Semi-transparent white
					img.Set(cx, cy, color.RGBA{255, 255, 255, 180})
				}
			}
		}
	}

	// Sync arrows
	arrowY := size - 200
	arrowX := centerX

	// Left arrow (curved up)
	for i := 0; i < 60; i++ {
		for thickness := 0; thickness < 10; thickness++ {
			angle := math.Pi + 0.3 + float64(i)/100.0
			r := 60 + float64(thickness)
			ax := arrowX - 80 + int(r*math.Cos(angle))
			ay := arrowY + int(r*math.Sin(angle))
			if ax >= 0 && ax < size && ay >= 0 && ay < size {
				img.Set(ax, ay, color.RGBA{255, 255, 255, 255})
			}
		}
	}

	// Right arrow (curved down)
	for i := 0; i < 60; i++ {
		for thickness := 0; thickness < 10; thickness++ {
			angle := 0.3 - float64(i)/100.0
			r := 60 + float64(thickness)
			ax := arrowX + 80 + int(r*math.Cos(angle))
			ay := arrowY - int(r*math.Sin(angle))
			if ax >= 0 && ax < size && ay >= 0 && ay < size {
				img.Set(ax, ay, color.RGBA{255, 255, 255, 255})
			}
		}
	}

	// Save high-resolution icon
	f, err := os.Create("../build/icon.png")
	if err != nil {
		panic(err)
	}
	defer f.Close()

	if err := png.Encode(f, img); err != nil {
		panic(err)
	}

	// Also save as appicon.png
	f2, err := os.Create("../appicon.png")
	if err != nil {
		panic(err)
	}
	defer f2.Close()

	if err := png.Encode(f2, img); err != nil {
		panic(err)
	}

	println("Icons created: build/icon.png and appicon.png")
}
