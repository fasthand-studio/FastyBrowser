//go:build windows

package main

import (
	"fmt"

	"golang.org/x/sys/windows/registry"
)

var accentColours = map[string][2]string{ // light, dark
	"blue":     {"#3584e4", "#78aeed"},
	"purple":   {"#9141ac", "#c061cb"},
	"green":    {"#26a269", "#57e389"},
	"orange":   {"#e66100", "#ffa348"},
	"red":      {"#e01b24", "#ff7b63"},
	"graphite": {"#5e5c64", "#c0bfbc"},
}

// accentHex gives the highlight colour for the chosen accent in the current theme.
func (a *app) accentHex() string {
	dark := a.pal().dark
	i := 0
	if dark {
		i = 1
	}
	if c, ok := accentColours[a.settings.Accent]; ok {
		return c[i]
	}
	// "system": the colour picked in Windows Settings, Personalisation, Colours.
	if k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\DWM`, registry.QUERY_VALUE); err == nil {
		defer k.Close()
		if v, _, err := k.GetIntegerValue("AccentColor"); err == nil { // 0xAABBGGRR
			r, g, b := uint8(v), uint8(v>>8), uint8(v>>16)
			if dark { // lift it a little so it reads on dark surfaces
				r, g, b = lift(r), lift(g), lift(b)
			}
			return fmt.Sprintf("#%02x%02x%02x", r, g, b)
		}
	}
	return accentColours["blue"][i]
}

func lift(c uint8) uint8 {
	v := int(c) + (255-int(c))*30/100
	return uint8(v)
}
