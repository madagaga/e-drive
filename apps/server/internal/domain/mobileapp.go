package domain

// AppPackage describes the Android application file the instance serves.
type AppPackage struct {
	Version     string // X.Y.Z
	VersionCode int
	Size        int64
	SHA256      string // lowercase hexadecimal
}
