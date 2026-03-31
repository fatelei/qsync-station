package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
)

func main() {
	// Create a 512x512 image
	size := 512
	img := image.NewRGBA(image.Rect(0, 0, size, size))

	// Draw gradient background (blue)
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			// Blue gradient
			r := 26 + (53-26)*x/size
			g := 95 + (132-95)*x/size
			b := 180 + (228-180)*x/size
			img.Set(x, y, color.RGBA{uint8(r), uint8(g), uint8(b), 255})
		}
	}

	// Draw rounded corners (simplified)
	corner := 80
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

	// Draw white circle for background
	centerX, centerY := size/2, size/2
	circleRadius := 140
	for y := centerY - circleRadius; y < centerY+circleRadius; y++ {
		for x := centerX - circleRadius; x < centerX+circleRadius; x++ {
			dx := x - centerX
			dy := y - centerY
			if dx*dx+dy*dy <= circleRadius*circleRadius {
				img.Set(x, y, color.RGBA{255, 255, 255, 255})
			}
		}
	}

	// Draw "Q" text using simple shapes
	// Outer circle
	qRadius := 100
	for y := centerY - qRadius; y < centerY+qRadius; y++ {
		for x := centerX - qRadius; x < centerX+qRadius; x++ {
			dx := x - centerX
			dy := y - centerY
			dist := dx*dx + dy*dy
			if dist >= qRadius*qRadius-2000 && dist <= qRadius*qRadius {
				img.Set(x, y, color.RGBA{26, 95, 180, 255})
			}
		}
	}

	// Q tail (diagonal line)
	for i := 0; i < 30; i++ {
		for j := 0; j < 8; j++ {
			tx := centerX + 70 + i + j/2
			ty := centerY + 70 + i/2 + j
			if tx >= 0 && tx < size && ty >= 0 && ty < size {
				img.Set(tx, ty, color.RGBA{26, 95, 180, 255})
			}
		}
	}

	// Draw folder icon below
	folderY := centerY + 120
	folderW := 200
	folderH := 80
	for y := folderY; y < folderY+folderH; y++ {
		for x := centerX - folderW/2; x < centerX+folderW/2; x++ {
			if x >= 0 && x < size && y >= 0 && y < size {
				// Semi-transparent white
				img.Set(x, y, color.RGBA{255, 255, 255, 180})
			}
		}
	}

	// Draw sync arrows at bottom
	arrowY := size - 100
	arrowX := centerX

	// Left arrow
	for i := 0; i < 40; i++ {
		for j := 0; j < 6; j++ {
			r := 50 + float64(j)
			ax := arrowX - 60 + int(r*0.5)
			ay := arrowY + int(r*0.3)
			if ax >= 0 && ax < size && ay >= 0 && ay < size {
				img.Set(ax, ay, color.RGBA{255, 255, 255, 255})
			}
		}
	}

	// Right arrow
	for i := 0; i < 40; i++ {
		for j := 0; j < 6; j++ {
			r := 50 + float64(j)
			ax := arrowX + 60 - int(r*0.5)
			ay := arrowY - int(r*0.3)
			if ax >= 0 && ax < size && ay >= 0 && ay < size {
				img.Set(ax, ay, color.RGBA{255, 255, 255, 255})
			}
		}
	}

	// Save the image
	f, err := os.Create("../build/icon.png")
	if err != nil {
		panic(err)
	}
	defer f.Close()

	if err := png.Encode(f, img); err != nil {
		panic(err)
	}

	println("Icon created: build/icon.png")
}
