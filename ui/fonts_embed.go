package ui

import _ "embed"

// Embedded open-source Geist & Geist Mono fonts (vercel/geist-font v1.9.2, SIL OFL 1.1).
// Loaded in-memory via Win32 AddFontMemResourceEx — zero external files or installation required.

//go:embed fonts/Geist-Regular.ttf
var FontGeistRegular []byte

//go:embed fonts/Geist-Medium.ttf
var FontGeistMedium []byte

//go:embed fonts/Geist-SemiBold.ttf
var FontGeistSemiBold []byte

//go:embed fonts/Geist-Bold.ttf
var FontGeistBold []byte

//go:embed fonts/GeistMono-Regular.ttf
var FontGeistMonoRegular []byte
