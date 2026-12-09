package auth

// Huquq kalitlari. "route" turidagi kalitlarga Ko'rish/Boshqarish darajasi beriladi,
// "action" turidagi kalitlar faqat "manage" (bor/yo'q) bo'ladi.
const (
	LevelView   = "view"
	LevelManage = "manage"
)

type PermissionDef struct {
	Key   string `json:"key"`
	Kind  string `json:"kind"` // route | action
	Group string `json:"group"`
	Label string `json:"label"`
}

var Catalog = []PermissionDef{
	{"dashboard", "route", "Boshqaruv", "Jonli panel"},
	{"plans", "route", "Ishlab chiqarish", "Reja"},
	{"reports", "route", "Hisobotlar", "Hisobotlar"},
	{"products", "route", "Ma'lumotnomalar", "Modellar"},
	{"lines", "route", "Ma'lumotnomalar", "Liniyalar"},
	{"shifts", "route", "Ma'lumotnomalar", "Smenalar"},
	{"downtime-reasons", "route", "Ma'lumotnomalar", "To'xtalish sabablari"},
	{"label-templates", "route", "Label", "Label shablonlari"},
	{"printers", "route", "Label", "Printerlar"},
	{"users", "route", "Tizim", "Foydalanuvchilar"},
	{"telegram", "route", "Tizim", "Telegram"},
	{"mobile", "route", "Mobil", "Mobil ilovaga kirish"},
	{"labels.void", "action", "Amallar", "Labelni bekor qilish"},
	{"labels.reprint", "action", "Amallar", "Eski labelni qayta chop etish"},
	{"handover.force", "action", "Amallar", "Topshirishni majburan yopish"},
	{"plans.lock", "action", "Amallar", "Rejani tasdiqlash / tasdiqni bekor qilish"},
}

func PermissionKind(key string) (string, bool) {
	for _, p := range Catalog {
		if p.Key == key {
			return p.Kind, true
		}
	}
	return "", false
}

// Perms foydalanuvchi huquqlari: kalit -> daraja.
type Perms map[string]string

func (p Perms) Has(key, level string) bool {
	have, ok := p[key]
	if !ok {
		return false
	}
	if level == LevelView {
		return have == LevelView || have == LevelManage
	}
	return have == LevelManage
}
