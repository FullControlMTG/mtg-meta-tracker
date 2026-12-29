package domain

// A user's effective role in a cube. Owner comes from cubes.owner_id; admin and
// member from the user's cube_members row. A non-member has no role ("").
const (
	CubeRoleOwner  = "owner"
	CubeRoleAdmin  = "admin"
	CubeRoleMember = "member"
)
