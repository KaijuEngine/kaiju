package soloud

// This file corresponds to include/soloud_error.h (SoLoud 20200207),
// plus the Soloud::getErrorString switch from src/core/soloud.cpp.

// SOLOUD_ERRORS mirrors enum SOLOUD_ERRORS from include/soloud_error.h.
const (
	SO_NO_ERROR       Result = 0 // No error
	INVALID_PARAMETER Result = 1 // Some parameter is invalid
	FILE_NOT_FOUND    Result = 2 // File not found
	FILE_LOAD_FAILED  Result = 3 // File found, but could not be loaded
	DLL_NOT_FOUND     Result = 4 // DLL not found, or wrong DLL
	OUT_OF_MEMORY     Result = 5 // Out of memory
	NOT_IMPLEMENTED   Result = 6 // Feature not implemented
	UNKNOWN_ERROR     Result = 7 // Other error
)

// errorStrings mirrors the switch in Soloud::getErrorString
// (src/core/soloud.cpp). Note the C++ code comments out the UNKNOWN_ERROR
// case and falls through to the same string as the default; that behavior
// is kept 1:1, so UNKNOWN_ERROR maps to "Other error" via the fallback.
var errorStrings = [...]string{
	SO_NO_ERROR:       "No error",
	INVALID_PARAMETER: "Some parameter is invalid",
	FILE_NOT_FOUND:    "File not found",
	FILE_LOAD_FAILED:  "File found, but could not be loaded",
	DLL_NOT_FOUND:     "DLL not found, or wrong DLL",
	OUT_OF_MEMORY:     "Out of memory",
	NOT_IMPLEMENTED:   "Feature not implemented",
}

// GetErrorString translates an error number to a string, matching
// Soloud::getErrorString in src/core/soloud.cpp. The C++ method carries no
// instance state; when the Soloud type is introduced (Phase 3), its
// GetErrorString method will delegate here.
func GetErrorString(aErrorCode Result) string {
	if int(aErrorCode) < len(errorStrings) {
		return errorStrings[aErrorCode]
	}
	return "Other error"
}
