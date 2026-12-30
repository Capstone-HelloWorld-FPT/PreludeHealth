package care

var Limbs = []string{"left_arm", "right_arm", "left_leg", "right_leg"}

var limbNames = map[string]string{
	"left_arm": "tay trái", "right_arm": "tay phải", "left_leg": "chân trái", "right_leg": "chân phải",
}

func LimbName(region string) string { return limbNames[region] }
