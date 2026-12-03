package ui

const fogSource = `package main

var Time float
var Bass float
var Deep vec4
var Fog vec4

func hash(p vec2) float {
	return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453)
}

func noise(p vec2) float {
	i := floor(p)
	f := fract(p)
	u := f * f * (3.0 - 2.0*f)
	a := hash(i)
	b := hash(i + vec2(1, 0))
	c := hash(i + vec2(0, 1))
	d := hash(i + vec2(1, 1))
	return mix(mix(a, b, u.x), mix(c, d, u.x), u.y)
}

func fbm(p vec2) float {
	v := 0.0
	amp := 0.5
	for i := 0; i < 5; i++ {
		v += amp * noise(p)
		p = p*2.03 + vec2(1.7, 9.2)
		amp *= 0.5
	}
	return v
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	p := pos / size.y * 2.4
	t := Time
	rise := vec2(0, t*0.1)
	q := vec2(fbm(p+rise+vec2(0, t*0.04)), fbm(p+rise+vec2(5.2, 1.3)-vec2(t*0.05, 0)))
	f := fbm(p + rise + 0.9*q)
	bank := fbm(p*0.45 + rise*0.6 + vec2(3.7, 0))
	cloud := smoothstep(0.3-0.06*Bass, 0.78, f) * (0.45 + 0.75*smoothstep(0.3, 0.65, bank))
	m := smoothstep(-0.1, 0.4, uv.y) * (1.0 - 0.5*smoothstep(0.65, 1.0, uv.y))
	c := mix(Deep.rgb, Fog.rgb, min(cloud*m*(0.85+0.35*Bass), 1.0))
	g := length((uv - vec2(0.5, 0.42)) * vec2(1.0, 1.25))
	c *= 1.08 - 0.45*smoothstep(0.2, 0.85, g)
	cell := size.y / 22
	sp := (pos + vec2(0, t*cell*0.9)) / cell
	id := floor(sp)
	h := hash(id + vec2(3.1, 7.7))
	if h > 0.93 {
		at := vec2(hash(id+vec2(1.3, 2.9)), hash(id+vec2(8.1, 4.3)))*0.8 + 0.1
		d := length((fract(sp)-at)*cell) / max(cell*0.05, 0.7)
		glint := 0.5 + 0.5*sin(t*(1.5+2.0*h)+h*40.0)
		c += vec3(0.75, 0.82, 1.0) * exp(-d*d) * glint * (0.25 + 0.3*m)
	}
	return vec4(c, 1)
}
`

// silkSource 是丝绸。
const silkSource = `package main

var Time float
var Bass float
var High float
var Deep vec4
var C1 vec4
var C2 vec4
var C3 vec4
var C4 vec4
var Pointer vec4
var Pull vec2

func hash(p vec2) float {
	return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453)
}

func slope(p vec2) vec2 {
	q := vec2(dot(p, vec2(127.1, 311.7)), dot(p, vec2(269.5, 183.3)))
	return -1.0 + 2.0*fract(sin(q)*43758.5453)
}

func wave(p vec2) float {
	i := floor(p)
	f := fract(p)
	u := f * f * f * (f*(f*6.0-15.0) + 10.0)
	a := dot(slope(i), f)
	b := dot(slope(i+vec2(1, 0)), f-vec2(1, 0))
	c := dot(slope(i+vec2(0, 1)), f-vec2(0, 1))
	d := dot(slope(i+vec2(1, 1)), f-vec2(1, 1))
	return mix(mix(a, b, u.x), mix(c, d, u.x), u.y)
}

func folds(p vec2) float {
	v := 0.0
	amp := 0.5
	for i := 0; i < 4; i++ {
		v += amp * wave(p)
		p = vec2(0.8*p.x+0.6*p.y, -0.6*p.x+0.8*p.y)*2.03 + 11.7
		amp *= 0.5
	}
	return v
}

func strands(p vec2) vec2 {
	d := p - Pointer.xy
	g := exp(-dot(d, d)*7.0) * Pointer.z
	p += vec2(-d.y, d.x)*g*0.9 + Pull*g*0.35
	return vec2(0.878*p.x+0.479*p.y, -0.479*p.x+0.878*p.y) * vec2(0.26, 0.9)
}

func band(x float, sharp float) float {
	return pow(0.5+0.5*sin(x), sharp)
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	px := 1.0 / size.y
	p := vec2(pos.x-0.5*size.x, 0.5*size.y-pos.y) * px
	t := Time
	s := strands(p)
	q := vec2(folds(s*1.1+vec2(0, t*0.11)), folds(s*1.1+vec2(4.7, 1.9-t*0.09)))
	sr := s*1.2 + q*1.5
	r := vec2(folds(sr+vec2(1.7, 9.2)+t*0.06), folds(sr+vec2(8.3, 2.8)-t*0.05))
	f := folds(s + r*1.7 + vec2(t*0.03, 0))
	ph := f*1.5 + r.x*0.8 + q.y*0.4
	m1 := smoothstep(-0.22, 0.14, q.x)
	m2 := smoothstep(-0.16, 0.2, q.y)
	m3 := smoothstep(-0.1, 0.22, r.y)
	m4 := smoothstep(0.0, 0.26, r.x-q.x)
	swell := 0.92 + 0.14*Bass
	c := Deep.rgb
	c = mix(c, C1.rgb, band(ph*6.0, 2.6)*m1*0.92*swell)
	c = mix(c, C2.rgb, band(ph*5.0+2.1, 3.4)*m2*0.85*swell)
	c = mix(c, C3.rgb, band(ph*9.0+4.0, 8.0)*m3*0.8*swell)
	c = mix(c, C4.rgb, band(ph*15.0+1.0, 18.0)*m4*0.9)
	rx := r + vec2(dfdx(r.x), dfdx(r.y))
	ry := r - vec2(dfdy(r.x), dfdy(r.y))
	fx := folds(strands(p+vec2(px, 0)) + rx*1.7 + vec2(t*0.03, 0))
	fy := folds(strands(p+vec2(0, px)) + ry*1.7 + vec2(t*0.03, 0))
	broad := r.x*0.8 + q.y*0.4
	gr := vec2((fx-f)*1.5+dfdx(broad), (fy-f)*1.5-dfdy(broad)) * size.y * 0.045
	n := normalize(vec3(-gr, 1.0))
	lit := dot(n, normalize(vec3(0.35, 0.55, 0.76)))
	c *= 0.7 + 0.42*lit
	spec := pow(max(dot(n, normalize(vec3(0.2, 0.4, 0.9))), 0.0), 40.0)
	c += spec * 0.1 * (1.0 + 0.8*High) * (0.5 + C4.rgb)
	vc := pos/size - 0.5
	c *= 1.0 - 0.3*dot(vc, vc)
	c += (hash(pos*1.31+vec2(0.7, 3.3)) - 0.5) * 0.008
	return vec4(clamp(c, 0.0, 1.0), 1)
}
`

// bokehSource 是光斑。
const bokehSource = sceneHead + sceneNoise + `
func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	aspect := size.x / size.y
	p := vec2(uv.x*aspect, uv.y)
	t := Time
	lamp := vec2(0.14*aspect, 0.04)
	glow := exp(-dot(p-lamp, p-lamp) * 1.5)
	c := Deep.rgb * (1.15 - 0.45*uv.y)
	c += A.rgb * glow * (0.11 + 0.04*Bass)
	c += C.rgb * glow * glow * (0.035 + 0.015*Bass)
	fp := p * 1.7
	rise := vec2(t*0.012, t*0.03)
	q := fbm(fp + rise + vec2(0, t*0.02))
	haze := smoothstep(0.32, 0.8, fbm(fp+rise+vec2(5.2, 1.3)+1.1*q))
	c += mix(A.rgb, B.rgb, 0.4) * haze * (0.05 + 0.11*glow) * (0.9 + 0.2*Bass)
	for i := 0; i < 28; i++ {
		n := float(i)
		h1 := hash1(n*4.0 + 0.3)
		h2 := hash1(n*4.0 + 1.1)
		h3 := hash1(n*4.0 + 2.7)
		h4 := hash1(n*4.0 + 3.9)
		huge := 1.0 - step(2.5, n)
		near := step(17.5, n)
		rad := mix(0.016+0.036*h3, 0.05+0.11*h3*h3, near)
		rad = mix(rad, 0.26+0.14*h3, huge)
		soft := mix(mix(0.62, 0.16, near), 0.5, huge)
		speed := mix(0.4, 1.0, near) * (0.5 + 0.5*h4)
		span := max(1.5, 1.0+2.0*(rad+0.03))
		climb := fract(n*0.754878+0.2*h2-t*0.012*speed/span)*span - (span-1.0)/2.0
		at := vec2(fract(n*0.618034+0.13*h1)*(aspect+0.4)-0.2, climb)
		at += vec2(0.04*sin(t*(0.1+0.12*h4)+h2*6.28), 0.025*sin(t*(0.15+0.1*h1)+h4*6.28))
		rel := (p - at) / rad
		d := length(rel)
		if d < 1.0 {
			disc := 1.0 - smoothstep(1.0-soft, 1.0, d)
			rim := smoothstep(1.0-soft*2.4, 1.0-soft*0.7, d) * disc * near
			shade := 0.86 - 0.14*rel.y - 0.1*rel.x
			col := mix(A.rgb, B.rgb, smoothstep(0.25, 0.75, h4))
			col = mix(col, C.rgb, smoothstep(0.7, 0.95, h1)*0.7)
			breath := 0.72 + 0.28*sin(t*(0.25+0.4*h2)+h3*30.0)
			lit := 0.55 + 1.1*exp(-dot(at-lamp, at-lamp)*1.2)
			amt := mix(0.06+0.06*h3, 0.1+0.1*h3, near)
			amt = mix(amt, 0.035, huge) * breath * lit * (0.9 + 0.2*Bass)
			light := col*(disc*shade*amt) + mix(col, vec3(1), 0.45)*(rim*amt*0.85)
			c = screen(c, light)
		}
	}
	g := length((uv - vec2(0.42, 0.36)) * vec2(1.0, 1.2))
	c *= 1.06 - 0.5*smoothstep(0.2, 0.95, g)
	c += grain(pos)
	return vec4(clamp(c, 0.0, 1.0), 1)
}
`

// auroraSource 是极光。
const auroraSource = sceneHead + sceneNoise + `
const horizon = 0.8

func curtain(x float, y float, t float, n float) vec3 {
	xs := x*(1.0+0.6*n) + n*3.7
	w1 := xs*1.7 + t*0.15 + n*2.1
	w2 := xs*3.9 - t*0.23 + n*4.7
	u := xs + 0.2*sin(w1) + 0.08*sin(w2)
	press := 1.0 / (0.35 + abs(1.0+0.34*cos(w1)+0.312*cos(w2)))
	hem := 0.52 - 0.25*n + 0.085*sin(xs*0.8+t*0.1+n) + 0.05*sin(u*2.3-t*0.18)
	d := hem - y
	if d < -0.08 {
		return vec3(0)
	}
	fine := 0.6*noise(vec2(u*13.0, t*0.3+n*7.0)) + 0.4*noise(vec2(u*31.0+4.0, t*0.45))
	broad := noise(vec2(u*4.0+n*11.0, t*0.16))
	surge := smoothstep(0.3, 0.8, noise(vec2(u*0.8-t*0.3, t*0.06+n*3.0)))
	beat := smoothstep(0.35, 0.75, noise(vec2(u*1.6-t*1.1, n*5.0)))
	life := 0.3 + 0.7*smoothstep(0.28, 0.62, noise(vec2(xs*0.45+3.0+n*9.0, t*0.045)))
	power := life * (0.55 + 0.7*surge + 0.7*Bass*beat)
	reach := (0.3 + 1.3*broad*broad) * (0.7 + 0.5*surge + 0.4*Bass)
	up := max(d, 0.0)
	body := exp(-up * (2.7 + 2.6*n) / reach)
	hot := exp(-up * 30.0)
	ray := 0.3 + 0.7*smoothstep(0.25, 0.75, 0.5*broad+0.5*fine)
	v := smoothstep(-0.08, 0.012, d) * (body*ray + 0.3*hot*(0.55+0.45*fine)) * press * power * (0.66 - 0.28*n)
	col := mix(A.rgb, B.rgb, smoothstep(0.02*reach, 0.5*reach, up))
	col = mix(col, C.rgb, 0.35*hot)
	return col * v
}

func hill(x float) float {
	return horizon - 0.003 - 0.02*noise(vec2(x*1.4+3.0, 1.0)) - 0.007*noise(vec2(x*5.0, 7.0))
}

func sky(x float, y float, t float) vec3 {
	c := Deep.rgb * (0.6 + 0.75*y*y)
	c += A.rgb * 0.07 * smoothstep(0.4, horizon, y) * (0.7 + 0.6*Bass)
	c = screen(c, curtain(x, y, t, 1.0))
	c = screen(c, curtain(x, y, t, 0.0))
	return mix(c, Deep.rgb*0.4, smoothstep(0.0, 0.005, y-hill(x)))
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	x := uv.x * size.x / size.y
	t := Time
	c := vec3(0)
	if uv.y < horizon {
		c = sky(x, uv.y, t)
	} else {
		depth := (uv.y - horizon) / (1.0 - horizon)
		wob := noise(vec2(x*16.0, uv.y*90.0-t*0.5)) - 0.5
		c = sky(x+0.01*wob*depth, horizon-(uv.y-horizon)*2.3-0.035*wob*(0.3+depth), t)
		c = c*(0.85-0.35*depth) + Deep.rgb*0.06
		c += A.rgb * 0.05 * smoothstep(0.7, 0.9, noise(vec2(x*9.0, uv.y*160.0+t*0.4))) * (1.0 - depth)
	}
	c += grain(pos)
	return vec4(clamp(c, 0.0, 1.0), 1)
}
`
