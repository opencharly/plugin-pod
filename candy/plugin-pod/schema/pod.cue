// plugin-pod's OWN self-contained CUE schema — the SINGLE SOURCE for this plugin's served
// declaration surface (there is no schema-less plugin: every plugin ships a non-empty schema over
// Describe). SELF-CONTAINED and PACKAGE-LESS: it references no base def and carries no package
// clause, so it compiles STANDALONE.
//
// The body of a `pod` node is not declared here: core derives it from the kind's row (DESIGN
// §17.1, `_deploymentKind`), so a copy would be a second definition of one shape (D-SCH-2). This
// definition names what the plugin serves.
#PodPlugin: {
	// The one registry key this plugin owns (D-ROLE-4).
	key: "kind:pod"
}
