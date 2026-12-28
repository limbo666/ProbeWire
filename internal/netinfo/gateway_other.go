//go:build !windows

package netinfo

func lookupDefaultGateways() map[int][]string {
	return map[int][]string{}
}
