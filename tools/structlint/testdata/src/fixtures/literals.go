package fixtures

type point struct{ X, Y int }

type points []point

var keyed = point{X: 1, Y: 2} // want "put each field of this struct literal on its own line"
var positional = point{1, 2} // want "put each field of this struct literal on its own line"
var table = points{
	{X: 1, Y: 2}, // want "put each field of this struct literal on its own line"
}
var pointerTable = map[string]*point{
	"point": {X: 1, Y: 2}, // want "put each field of this struct literal on its own line"
}
var packed = point{ // want "put each field of this struct literal on its own line"
	X: 1, Y: 2,
}
var multilineValue = point{ // want "put each field of this struct literal on its own line"
	X: func() int {
		return 1
	}(), Y: 2,
}
var expanded = point{
	X: 1,
	Y: 2,
}
var empty = point{}
var one = point{X: 1}
var mapping = map[string]int{"X": 1, "Y": 2}
var slice = []int{1, 2}

func genericStruct[T interface {
	~[]int | ~struct{ X, Y int }
	~struct{ X, Y int }
}]() T {
	return T{1, 2} // want "put each field of this struct literal on its own line"
}

func genericSlice[T interface {
	~[]int | ~struct{ X, Y int }
	~[]int
}]() T {
	return T{1, 2}
}
