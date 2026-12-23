package shared

func BuildID(buildHash string) string {
	if len(buildHash) > 16 {
		return buildHash[:16]
	}
	return buildHash
}
