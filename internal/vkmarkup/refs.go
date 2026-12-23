package vkmarkup

import "regexp"

// Ref is a VK post or photo that an address points to.
type Ref struct {
	Photo bool   // a photo, otherwise a post
	Key   string // "-1_2" for vk.com/wall-1_2 or vk.com/photo-1_2
}

var (
	vkAddressRe = regexp.MustCompile(`(?i)\b(?:[a-z0-9-]+\.)*(?:vk\.com|vk\.ru|vk\.me|vkontakte\.ru)/[^\s<>|\]]+`)
	photoRefRe  = regexp.MustCompile(`photo(-?\d+_\d+)`)
	wallRefRe   = regexp.MustCompile(`wall(-?\d+_\d+)`)
)

// Refs finds the VK posts and photos that the addresses in s point to, in
// order. s is plain text, see ToPlain: in the markup VK cuts long addresses.
// An address with both, like ?z=photo-1_2%2Fwall-1_3, shows the photo.
func Refs(s string) []Ref {
	var refs []Ref
	for _, address := range vkAddressRe.FindAllString(s, -1) {
		if m := photoRefRe.FindStringSubmatch(address); m != nil {
			refs = append(refs, Ref{Photo: true, Key: m[1]})
		} else if m := wallRefRe.FindStringSubmatch(address); m != nil {
			refs = append(refs, Ref{Key: m[1]})
		}
	}
	return refs
}
