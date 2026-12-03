package ui

// starsSource 是星空的底色（星点由 starsOverSource 叠加）。
const starsSource = sceneHead + sceneNoise + `
func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	p := pos / size.y * 2.0
	t := Time
	rise := vec2(t*0.018, -t*0.012)
	q := vec2(fbm(p+rise+vec2(0, t*0.01)), fbm(p+rise+vec2(5.2, 1.3)-vec2(t*0.012, 0)))
	f := fbm(p + rise + 0.9*q)
	bank := fbm(p*0.45 + rise*0.6 + vec2(3.7, 0))
	across := (uv.y - 0.46 + (uv.x-0.5)*0.36) * 2.0
	m := 0.3 + 0.7*exp(-across*across)
	cloud := smoothstep(0.34-0.05*Bass, 0.86, f) * (0.3 + 0.8*smoothstep(0.3, 0.65, bank)) * m
	c := Deep.rgb * (0.8 + 0.45*uv.y)
	c = mix(c, A.rgb, min(cloud*(0.5+0.3*Bass), 1.0))
	c += B.rgb * cloud * cloud * 0.12
	g := length((uv - vec2(0.5, 0.45)) * vec2(1.0, 1.2))
	c *= 1.06 - 0.4*smoothstep(0.25, 0.95, g)
	c += grain(pos)
	return vec4(clamp(c, 0.0, 1.0), 1)
}
`

// deepSource 是深海。
const deepSource = sceneHead + sceneNoise + `
func snow(pos vec2, cell float, seed float, dense float, rad float, t float) float {
	sp := pos / cell
	id := floor(sp) + vec2(seed, seed*1.7)
	h := hash(id)
	if h > dense {
		return 0.0
	}
	at := vec2(hash(id+vec2(1.3, 2.9)), hash(id+vec2(8.1, 4.3)))*0.6 + 0.2
	at += 0.1 * vec2(sin(t*(0.3+h)+h*40.0), cos(t*(0.25+0.5*h)+h*17.0))
	d := length((fract(sp)-at)*cell) / max(rad, 0.7)
	return exp(-d*d) * (0.4 + 0.6*hash(id+vec2(5.7, 0.9)))
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	aspect := size.x / size.y
	t := Time
	q := uv + vec2(0.012*sin(t*0.21+uv.y*3.0), 0.008*sin(t*0.17+uv.x*2.6))
	p := vec2(q.x*aspect, q.y)
	c := mix(A.rgb*0.4, Deep.rgb*0.7, smoothstep(0.0, 0.6, q.y))
	c = mix(c, Deep.rgb*0.2, smoothstep(0.45, 1.05, q.y))
	rel := p - vec2(0.3*aspect, -1.2)
	dist := length(rel)
	ang := rel.x / rel.y
	n1 := noise(vec2(ang*13.0+t*0.05, t*0.07))
	n2 := noise(vec2(ang*34.0-t*0.08, t*0.11+4.0))
	n3 := noise(vec2(ang*5.5+9.0, t*0.04))
	shaft := smoothstep(0.42-0.08*Bass, 0.85, 0.5*n1+0.25*n2+0.35*n3)
	reach := exp(-q.y * (2.1 - 0.5*Bass))
	wisp := 0.65 + 0.35*fbm(vec2(ang*10.0, dist*2.0-t*0.05))
	light := shaft * reach * wisp
	c += mix(B.rgb, C.rgb, 0.35) * light * (0.3 + 0.3*Bass)
	c += A.rgb * 0.16 * exp(-q.y*3.2) * (0.8 + 0.4*Bass)
	ca := noise(p*vec2(9.0, 5.0)+vec2(t*0.3, t*0.12)) * noise(p*vec2(7.0, 6.0)-vec2(t*0.22, -t*0.1))
	c += C.rgb * smoothstep(0.3, 0.6, ca) * 0.1 * (1.0 - smoothstep(0.0, 0.35, q.y))
	drift := size.y * 0.02 * sin(t*0.13)
	at := q * size
	s1 := snow(at+vec2(drift, -t*size.y*0.006), size.y/34, 3.0, 0.5, size.y*0.0016, t)
	s2 := snow(at+vec2(drift*1.6, -t*size.y*0.011), size.y/20, 7.0, 0.4, size.y*0.0028, t)
	s3 := snow(at+vec2(drift*2.4, -t*size.y*0.018), size.y/9, 11.0, 0.35, size.y*0.009, t)
	lit := 0.25 + 1.3*light + 0.5*reach
	c += C.rgb * (s1*0.22 + s2*0.36 + s3*0.1) * lit
	g := length((uv - vec2(0.45, 0.3)) * vec2(1.0, 1.1))
	c *= 1.05 - 0.4*smoothstep(0.3, 1.0, g)
	c += grain(pos)
	return vec4(clamp(c, 0.0, 1.0), 1)
}
`

// starsOverSource 是叠在若干景上的星点。
const starsOverSource = `package main

var Time float
var Bass float
var C vec4
var Opacity float
var Dense float
var Horizon float
var Shoot float
var Moon vec4

func hash(p vec2) float {
	return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453)
}

func hash1(n float) float {
	return hash(vec2(n*1.37, 17.0-n*0.61))
}

func starColor(warm float) vec3 {
	return mix(vec3(0.76, 0.85, 1.0), vec3(1.0, 0.9, 0.76), smoothstep(0.35, 0.95, warm))
}

func layer(pos vec2, cell float, seed float, dense float, rad float, t float) vec2 {
	sp := pos / cell
	id := floor(sp) + vec2(seed, seed*1.7)
	h := hash(id)
	if h > dense {
		return vec2(0)
	}
	at := vec2(hash(id+vec2(1.3, 2.9)), hash(id+vec2(8.1, 4.3)))*0.7 + 0.15
	bright := hash(id + vec2(5.7, 0.9))
	d := length((fract(sp)-at)*cell) / (rad * (0.75 + 0.5*bright))
	glint := 0.72 + 0.28*sin(t*(0.5+1.6*bright)+h*90.0)
	return vec2(exp(-d*d*1.4)*(0.25+0.75*bright*bright)*glint, hash(id+vec2(2.2, 6.1)))
}

func flare(pos vec2, cell float, seed float, dense float, t float) vec2 {
	sp := pos / cell
	id := floor(sp) + vec2(seed, seed*1.7)
	h := hash(id)
	if h > dense {
		return vec2(0)
	}
	at := vec2(hash(id+vec2(1.3, 2.9)), hash(id+vec2(8.1, 4.3)))*0.6 + 0.2
	bright := hash(id + vec2(5.7, 0.9))
	rel := (fract(sp) - at) * cell
	d := length(rel)
	glint := 0.8 + 0.2*sin(t*(0.4+1.1*bright)+h*90.0)
	v := exp(-d*d*0.55) + (0.1+0.08*Bass)*exp(-d*0.22)
	spike := exp(-abs(rel.x)*0.16)*exp(-rel.y*rel.y*1.1) + exp(-abs(rel.y)*0.16)*exp(-rel.x*rel.x*1.1)
	v += 0.28 * spike * smoothstep(0.45, 0.9, bright) * glint
	return vec2(v*(0.6+0.4*bright)*glint, hash(id+vec2(2.2, 6.1)))
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	t := Time
	turn := vec2(t*0.35, t*0.09)
	a := layer(pos+turn, 44.0, 1.0, 0.3*Dense, 0.8, t)
	b := layer(pos+turn*1.3, 96.0, 5.0, 0.3*Dense, 1.1, t)
	f := flare(pos+turn*1.6, 230.0, 9.0, 0.42*Dense, t)
	light := starColor(a.y)*a.x*0.75 + starColor(b.y)*b.x + mix(starColor(f.y), C.rgb, 0.15)*f.x
	light *= (1.0 - smoothstep(Horizon-min(0.25, Horizon*0.4), Horizon-0.02, uv.y)) * (1.0 - 0.3*uv.y)
	if Moon.z > 0.0 {
		light *= smoothstep(Moon.z, Moon.z*5.0, length((uv-Moon.xy)*vec2(size.x/size.y, 1)))
	}
	if Shoot > 0.5 {
		every := floor(t / 19.0)
		ph := t - every*19.0
		if ph < 1.0 {
			side := 1.0
			if hash1(every+11.0) > 0.5 {
				side = -1.0
			}
			dir := normalize(vec2(side*(0.8+0.4*hash1(every+7.0)), 0.3+0.3*hash1(every+9.0)))
			from := vec2((0.5-side*(0.1+0.25*hash1(every+0.5)))*size.x, (0.06+0.3*hash1(every+3.5))*size.y)
			rel := pos - (from + dir*ph*0.5*size.y)
			behind := -dot(rel, dir)
			off := rel.x*dir.y - rel.y*dir.x
			trail := 0.0
			if behind > 0.0 {
				trail = exp(-behind/(0.09*size.y)) * exp(-off*off*0.9/(1.0+behind*0.03))
			}
			show := smoothstep(0.0, 0.12, ph) * (1.0 - smoothstep(0.55, 1.0, ph))
			light += vec3(0.88, 0.94, 1.0) * (0.6*trail + exp(-dot(rel, rel)*0.35)) * show
		}
	}
	light = min(light, vec3(1))
	return vec4(light, max(light.r, max(light.g, light.b))) * Opacity
}
`

// poolShared 是波纹/月夜共用的水滴与落叶 uniform。
const poolShared = `
var Drops [8]vec4
var Leaves [6]vec4

const life = 3.4

func reach(age float) float {
	return 0.34 * (1.0 - exp(-0.7*age))
}

func dropAt(dr vec4, aspect float) vec2 {
	return vec2(dr.x*aspect, 0.08+0.84*dr.y)
}

func leaf(p vec2, lf vec4, aspect float, soft float) vec2 {
	if lf.w <= 0.0 {
		return vec2(0)
	}
	rel := p - vec2(lf.x*aspect, lf.y)
	l := vec2(rel.x*cos(lf.z)+rel.y*sin(lf.z), rel.y*cos(lf.z)-rel.x*sin(lf.z)) / lf.w
	wide := 0.34 * (1.0 - l.x*l.x)
	return vec2(smoothstep(0.0, soft/lf.w, wide-abs(l.y)), l.y/0.34)
}
`

// poolSource 是波纹的水体。
const poolSource = sceneHead + sceneNoise + poolShared + `
func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	aspect := size.x / size.y
	p := vec2(uv.x*aspect, uv.y)
	t := Time
	bend := vec2(0)
	wash := 0.0
	for i := 0; i < 8; i++ {
		dr := Drops[i]
		age := t - dr.z
		if dr.w > 0.0 && age > 0.0 && age < life {
			off := p - dropAt(dr, aspect)
			d := length(off)
			u := d - reach(age)
			env := exp(-u*u/0.0012) * dr.w * (1.0 - age/life)
			bend += off / max(d, 0.0001) * (sin(u*110.0) * env * 0.012)
			wash += env * smoothstep(0.0, 0.3, age)
		}
	}
	v := 0.5 + 0.25*sin(p.x*3.1+t*0.07+1.3*sin(p.y*2.3-t*0.05)) + 0.25*sin(p.y*3.7-t*0.06+1.1*sin(p.x*2.9+t*0.04))
	v += 0.3*(0.5-0.5*(uv.x+uv.y)) + 0.05*Bass
	e := 2.2 / size.y
	c := Deep.rgb
	c = mix(c, A.rgb, smoothstep(-e, e, v-0.56))
	c = mix(c, B.rgb, smoothstep(-e, e, v-0.8))
	c = mix(c, B.rgb, min(0.3*wash, 0.4))
	for n := 0; n < 6; n++ {
		lf := leaf(p+bend-vec2(0.012, 0.018), Leaves[n], aspect, 5.0/size.y)
		c = mix(c, Deep.rgb*0.76, 0.5*lf.x)
	}
	c += grain(pos)
	return vec4(clamp(c, 0.0, 1.0), 1)
}
`

// poolOverSource 是波纹的水网/涟漪/闪光/落叶。
const poolOverSource = `package main

var Time float
var Bass float
var C vec4
var Opacity float
` + poolShared + `
func hash(p vec2) float {
	return fract(sin(dot(p, vec2(127.1, 311.7))) * 43758.5453)
}

func spot(g vec2, t float) vec2 {
	h := vec2(hash(g), hash(g+vec2(17.3, 5.1)))
	return 0.5 + 0.36*sin(t*0.45+6.2831853*h)
}

func net(x vec2, t float) float {
	n := floor(x)
	f := fract(x)
	mg := vec2(0)
	mr := vec2(0)
	md := 8.0
	for j := 0; j < 3; j++ {
		for i := 0; i < 3; i++ {
			g := vec2(float(i)-1.0, float(j)-1.0)
			r := g + spot(n+g, t) - f
			d := dot(r, r)
			if d < md {
				md = d
				mr = r
				mg = g
			}
		}
	}
	md = 8.0
	for j := 0; j < 3; j++ {
		for i := 0; i < 3; i++ {
			g := mg + vec2(float(i)-1.0, float(j)-1.0)
			r := g + spot(n+g, t) - f
			if dot(mr-r, mr-r) > 0.00001 {
				md = min(md, dot(0.5*(mr+r), normalize(r-mr)))
			}
		}
	}
	return md
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	aspect := size.x / size.y
	p := vec2(uv.x*aspect, uv.y)
	t := Time
	thick := max(1.0, size.y/820.0)
	col := vec3(0)
	al := 0.0
	ring := 0.0
	bend := vec2(0)
	for i := 0; i < 8; i++ {
		dr := Drops[i]
		age := t - dr.z
		if dr.w > 0.0 && age > 0.0 && age < life {
			off := p - dropAt(dr, aspect)
			d := length(off)
			r := reach(age)
			u := d - r
			bend += off / max(d, 0.0001) * (sin(u*110.0) * exp(-u*u/0.0012) * dr.w * (1.0 - age/life) * 0.012)
			left := 1.0 - age/life
			fade := min(dr.w*1.2, 1.0) * pow(left, 1.5)
			w := thick * (1.9 - 1.1*age/life)
			for k := 0; k < 3; k++ {
				n := float(k)
				rr := r * (1.0 - 0.28*n)
				far := abs(d-rr) * size.y
				wk := w * (1.0 - 0.22*n)
				show := smoothstep(0.012, 0.03, rr) * (1.0 - 0.33*n)
				ring = max(ring, (1.0-smoothstep(wk-0.7, wk+0.7, far))*fade*show)
			}
		}
	}
	sway := vec2(sin(p.y*6.3+t*0.31)+0.45*sin(p.y*15.0+p.x*4.0-t*0.42), cos(p.x*5.7-t*0.27)+0.45*cos(p.x*14.0+p.y*5.0+t*0.37))
	q := (p + bend + 0.04*sway) * 3.6
	far := net(q, t) / 3.6 * size.y
	w := 0.0022 * size.y * (0.75 + 0.6*smoothstep(-0.6, 0.8, sin(q.x*1.3+q.y*0.9+t*0.2)))
	web := (1.0 - smoothstep(w-0.7, w+0.7, far)) * (0.36 + 0.3*Bass)
	col = C.rgb * web
	al = web
	col = col*(1.0-ring) + C.rgb*ring
	al = al*(1.0-ring) + ring
	cell := size.y / 3.3
	sp := pos / cell
	id := floor(sp)
	h := hash(id + vec2(3.7, 9.1))
	if h < 0.62 {
		h2 := hash(id + vec2(8.3, 1.9))
		at := vec2(hash(id+vec2(1.3, 2.9)), hash(id+vec2(6.1, 4.3)))*0.6 + 0.2
		tw := pow(max(sin(t*(0.5+0.7*h2)+h*60.0), 0.0), 5.0)
		rad := (0.015 + 0.016*h2) * size.y * (0.4 + 0.6*tw) * (0.9 + 0.3*Bass)
		rel := abs((fract(sp)-at)*cell) / rad
		star := pow(rel.x, 0.55) + pow(rel.y, 0.55)
		m := (1.0 - smoothstep(0.9, 1.0, star)) * smoothstep(0.0, 0.25, tw)
		col = col*(1.0-m) + vec3(1)*m
		al = al*(1.0-m) + m
	}
	for k := 0; k < 6; k++ {
		lf := leaf(p, Leaves[k], aspect, 1.4/size.y)
		if lf.x > 0.0 {
			green := mix(vec3(0.62, 0.82, 0.36), vec3(0.8, 0.92, 0.46), step(0.0, lf.y))
			green = mix(vec3(0.5, 0.72, 0.3), green, smoothstep(0.03, 0.09, abs(lf.y)))
			col = col*(1.0-lf.x) + green*lf.x
			al = al*(1.0-lf.x) + lf.x
		}
	}
	return vec4(col, al) * Opacity
}
`

// moonSource 是月夜。
const moonSource = sceneHead + sceneNoise + `
var Drops [8]vec4

const horizon = 0.32
const life = 4.5

const moonAt = 0.6
const moonUp = 0.105
const moonR = 0.028

func plane(x float, y float) vec2 {
	z := 1.0 / (y - horizon + 0.2)
	return vec2(x*z*0.45, z)
}

func peak(x float) float {
	return 1.0 - abs(sin(x))
}

func sky(x float, up float, mx float, t float, soft float) vec3 {
	c := Deep.rgb * (0.42 + 1.0*exp(-max(up, 0.0)*3.4))
	rel := vec2(x-mx, up-moonUp)
	d := length(rel)
	veil := smoothstep(0.4, 0.82, fbm(vec2(x*1.9+t*0.012, up*9.0)+vec2(3.1, 0.7)))
	wide := 1.0 / (1.0 + d*d*10.0)
	near := exp(-d * 7.5)
	c += A.rgb * wide * (0.24 + 0.1*Bass)
	c += mix(A.rgb, B.rgb, 0.6) * near * (0.26 + 0.12*Bass)
	c += mix(B.rgb, C.rgb, 0.5) * 0.2 * exp(-d*24.0)
	c += mix(A.rgb, B.rgb, 0.5) * veil * (0.025 + 0.2*near + 0.09*wide)
	face := mix(B.rgb, C.rgb, 0.75)
	disc := (1.0 - smoothstep(moonR-0.008, moonR+0.005, d)) * (1.0 - soft)
	if disc > 0.0 {
		seas := noise(rel*42.0+vec2(4.3, 1.9)) + 0.5*noise(rel*95.0+vec2(1.1, 7.7)) - 0.75
		c = mix(c, max(face*(0.93-0.16*d*d/(moonR*moonR)+0.13*seas), c*(1.12+0.13*seas)), disc*(0.97-0.3*veil))
	}
	c += face * 0.8 * exp(-d*d*330.0) * soft
	under := 1.0 / (1.0 + (x-mx)*(x-mx)*5.0)
	far := (0.02 + 0.1*(0.5*peak(x*1.3+0.4)+0.32*peak(x*2.9+2.0)+0.18*(0.5+0.5*sin(x*7.1+1.0)))) * (1.0 - 0.5*exp(-(x-mx)*(x-mx)*7.0))
	c = mix(c, Deep.rgb*0.52+A.rgb*(0.02+0.07*under), 0.85*smoothstep(0.0, 0.009, far-up))
	nigh := 0.006 + 0.055*(0.6*peak(x*2.3+5.0)+0.4*(0.5+0.5*sin(x*5.9+1.3)))*(0.3+0.7*(0.5+0.5*sin(x*1.1+3.6)))
	c = mix(c, Deep.rgb*0.3+A.rgb*0.02*under, 0.94*smoothstep(0.0, 0.007, nigh-up))
	mist := exp(-abs(up)*27.0) * (0.55 + 0.45*noise(vec2(x*2.2+t*0.02, 1.7)))
	c = mix(c, Deep.rgb*0.75+A.rgb*0.05+B.rgb*(0.13+0.27*under), 0.78*mist)
	return c
}

func turn(p vec2) vec2 {
	a := hash(p) * 6.2831853
	return vec2(cos(a), sin(a))
}

func wave(p vec2) float {
	i := floor(p)
	f := fract(p)
	u := f * f * f * (f*(f*6.0-15.0) + 10.0)
	a := dot(turn(i), f)
	b := dot(turn(i+vec2(1, 0)), f-vec2(1, 0))
	c := dot(turn(i+vec2(0, 1)), f-vec2(0, 1))
	d := dot(turn(i+vec2(1, 1)), f-vec2(1, 1))
	return mix(mix(a, b, u.x), mix(c, d, u.x), u.y)
}

func swell(pl vec2, t float, px float) vec2 {
	z2 := pl.y * pl.y
	f1 := smoothstep(1.5, 4.5, 0.085*px/z2)
	f2 := smoothstep(1.5, 4.5, 0.039*px/z2)
	f3 := smoothstep(1.5, 4.5, 0.019*px/z2)
	pa := vec2(0.906*pl.x+0.423*pl.y, -0.423*pl.x+0.906*pl.y)
	pb := vec2(0.94*pl.x-0.342*pl.y, 0.342*pl.x+0.94*pl.y)
	away := 1.3 * f1 * (wave(pa*vec2(6.2, 20.0)+vec2(t*0.1, t*0.3)) + wave(pb*vec2(5.4, 23.0)+vec2(40.0-t*0.08, -t*0.26)))
	away += 0.8 * f2 * (wave(pb*vec2(14.0, 44.0)+vec2(t*0.16, t*0.5)) + wave(pa*vec2(12.0, 51.0)+vec2(17.0-t*0.13, -t*0.44)))
	away += 0.5 * f3 * (wave(pa*vec2(30.0, 90.0)+vec2(t*0.2, t*0.8)) + wave(pb*vec2(27.0, 101.0)+vec2(9.0-t*0.2, -t*0.7)))
	across := 1.5*f1*wave(pb*vec2(7.0, 17.0)+vec2(71.0+t*0.09, t*0.2)) + 1.0*f2*wave(pa*vec2(15.0, 40.0)+vec2(53.0-t*0.12, -t*0.4)) + 0.6*f3*wave(pb*vec2(31.0, 83.0)+vec2(23.0+t*0.2, t*0.6))
	gust := 0.55 + 0.9*noise(pl*vec2(2.6, 1.1)+vec2(t*0.05, 3.0))
	return vec2(across, away) * gust
}

func Fragment(dst vec4, pos vec2) vec4 {
	size := rectSize()
	uv := pos / size
	aspect := size.x / size.y
	x := uv.x * aspect
	mx := moonAt * aspect
	t := Time
	c := vec3(0)
	if uv.y < horizon {
		c = sky(x, horizon-uv.y, mx, t, 0.0)
	} else {
		below := uv.y - horizon
		depth := below / (1.0 - horizon)
		pl := plane(x-0.5*aspect, uv.y)
		ring := vec2(0)
		splash := 0.0
		for i := 0; i < 8; i++ {
			dr := Drops[i]
			age := t - dr.z
			if dr.w > 0.0 && age > 0.0 && age < life {
				off := pl - plane((dr.x-0.5)*aspect, 0.5+0.46*dr.y)
				d := length(off)
				r := 0.012 + 0.058*age
				u := d - r
				k := (u + 0.036) / 0.052
				left := 1.0 - age/life
				amp := dr.w * smoothstep(0.0, 0.15, age) * pow(left, 1.3) / (1.0 + 3.0*r)
				ring += off / max(d, 0.0001) * (cos(u*150.0) * exp(-k*k) * amp)
				splash += exp(-d*d*7000.0) * dr.w * (1.0 - smoothstep(0.0, 0.32, age))
			}
		}
		ring *= smoothstep(1.5, 4.0, 0.042*size.y/(pl.y*pl.y))
		tilt := swell(pl, t, size.y)*(0.78+0.34*Bass) + ring*2.0
		up := max(below*(1.0+tilt.y), 0.002)
		c = sky(x+tilt.x*(0.012+0.24*below), up, mx, t, 1.0)
		hot := smoothstep(0.38, 0.72, max(c.r, max(c.g, c.b)))
		c *= mix(0.88-0.46*depth, 0.96, hot)
		c += Deep.rgb * 0.04
		c += mix(A.rgb, B.rgb, 0.6) * 0.07 * exp(-below*9.0) * (0.4 + 0.9*fbm(vec2(x*1.6+t*0.016, below*14.0)+vec2(1.3, 6.1)))
		lit := dot(ring, normalize(vec2((mx-x)*0.7, 1.0)))
		path := 1.0 / (1.0 + (x-mx)*(x-mx)*7.0)
		c += mix(A.rgb, C.rgb, 0.55) * max(lit, 0.0) * (0.5 + 0.9*path)
		c *= 1.0 - 0.45*clamp(-lit, 0.0, 1.0)
		c += C.rgb * 0.45 * min(splash, 1.0)
	}
	g := length((uv - vec2(0.56, 0.36)) * vec2(1.0, 1.15))
	c *= 1.05 - 0.4*smoothstep(0.3, 1.0, g)
	c += grain(pos)
	return vec4(clamp(c, 0.0, 1.0), 1)
}
`
