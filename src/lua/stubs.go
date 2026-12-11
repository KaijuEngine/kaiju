// LuaPort: temporary stubs for functions ported in later phases.
//
// These live here so early phases can compile and be tested in isolation.
// Each stub is replaced by the real 1:1 port in its phase:
//   - luaG_runerror -> Phase 5 (ldebug.go)
//   - luaG_findlocal -> Phase 5 (ldebug.go)
//   - luaG_tointerror/luaG_opinterror/luaG_concaterror/luaG_ordererror -> Phase 5
//   - luaD_call/luaD_callnoyield -> Phase 7 (ldo.go part 2)
//   - luaC_step -> Phase 4 (lgc.go; step machinery)
//   - luaC_fullgc -> Phase 4 (lgc.go)
//
// See PORTING.md.

package lua

// LuaError is a status-carrying error value panicked by luaD_throw.
type LuaError struct {
	Status TStatus
	L      *State
}

// errorstatus reports whether a status is a real error (> LUA_YIELD).
func errorstatus(s TStatus) bool { return s > LUA_YIELD }

// ---- lgc.c params (already ported in lobject.go) ---------------------------

const (
	PAUSE      = LUA_GCPPAUSE
	STEPMUL    = LUA_GCPSTEPMUL
	STEPSIZE   = LUA_GCPSTEPSIZE
	MINORMUL   = LUA_GCPMINORMUL
	MINORMAJOR = LUA_GCPMINORMAJOR
	MAJORMINOR = LUA_GCPMAJORMINOR
)

func setgcparam(g *global_State, p int, v int) {
	g.Gcparams[p] = luaO_codeparam(uint32(v))
}

func applygcparam(g *global_State, p int, x l_mem) l_mem {
	return luaO_applyparam(g.Gcparams[p], x)
}

// ---- luaG_runerror et al. are now real (ldebug.go) -------------------------

// ---- luaD_call / luaD_callnoyield (Phase 7, real in ldo_call.go) ------------

// luaD_anchorobj anchors an object in a table in the stack (ldo.c).
func luaD_anchorobj(L *State, anchor *Table, obj *GCObject) {
	s := L.Top.P
	setgcovalue(s2v(s), obj) // temporary anchor in the stack
	L.Top.P = stackAdvance(s, 1)
	luaH_set(L, anchor, s2v(s), s2v(s))
	L.Top.P = s // pop (restore original top)
}

// luaM_error raises the memory-error status.
func luaM_error(L *State) {
	luaD_throw(L, LUA_ERRMEM)
}

// luaD_closeprotected closes upvalues in protected mode (ldo.c).
func luaD_closeprotected(L *State, level int64, status TStatus) TStatus {
	old_ci := L.CI
	old_allowhooks := L.Allowhook
	for {
		pcl := &CloseP{Level: restorestack(L, level), Status: status}
		status = luaD_rawrunprotected(L, closepaux, pcl)
		if status == LUA_OK {
			return pcl.Status
		}
		L.CI = old_ci
		L.Allowhook = old_allowhooks
	}
}

// CloseP is the auxiliary struct for luaD_closeprotected.
type CloseP struct {
	Level  *StackValue
	Status TStatus
}

// closepaux calls luaF_close in protected mode.
func closepaux(L *State, pcl *CloseP) {
	luaF_close(L, pcl.Level, pcl.Status, 0)
}
