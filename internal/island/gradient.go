package island

import "github.com/egoist/mygo/ui/shader"

// Native per-pixel fill, evaluated in retained line coordinates but enabled only
// for the active character. Completed/future glyphs have no moving-light tail.
var lyricGradient = shader.MustCompile(`package main
var Axis float
var Radius float
var Progress float
var Active float
var Complete float
var Alpha float
var Shine float
func Fragment(dst vec4, pos vec2) vec4 {
    brightness := Complete
    if Active > 0 {
        d := pos.x-Axis
        t := clamp(abs(d)/Radius, 0, 1)
        spread := 1-t*t*(3-2*t)
        onset := smoothstep(0, .08, Progress)
        brightness = spread*onset
        if d <= 0 { brightness = 1-.1*(1-Progress)*(1-spread*onset) }
        brightness = clamp(brightness + Shine*.25*spread*(1-spread)*onset, 0, 1)
    }
    color := mix(vec3(98.0/255,99.0/255,106.0/255),vec3(1),brightness)
    if Active > 0 && Shine > 0 {
        // A virtual vertical band, evaluated only through the native glyph mask.
        // Keep slight headroom around it so the stroke intersection can peak white.
        envelope := smoothstep(0, .08, Progress)*(1-smoothstep(.92, 1, Progress))
        core := 1-smoothstep(.6, 2.4, abs(pos.x-Axis))
        color *= 1-.08*Shine*envelope
        color = mix(color, vec3(1), core*Shine*envelope)
    }
    return vec4(color*Alpha,Alpha)
}
`)
var gradientAxis = lyricGradient.Uniform("Axis")
var gradientRadius = lyricGradient.Uniform("Radius")
var gradientProgress = lyricGradient.Uniform("Progress")
var gradientActive = lyricGradient.Uniform("Active")
var gradientComplete = lyricGradient.Uniform("Complete")
var gradientAlpha = lyricGradient.Uniform("Alpha")
var gradientShine = lyricGradient.Uniform("Shine")
