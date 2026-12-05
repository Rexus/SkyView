def identified: type == "string" and length > 0;

.SchemaVersion == 2 and
.ArtifactType == "container_image" and
(.ArtifactName | identified) and
(.Results | type == "array" and length > 0 and all(.[];
    (.Target | identified) and (.Class | identified) and (.Type | identified) and
    (.Vulnerabilities == null or .Vulnerabilities == [])
)) and
(if $native_runtime then
    any(.Results[]; .Class == "os-pkgs") and
    any(.Results[]; .Type == "gobinary") and
    any(.Results[]; .Type == "jar")
else true end)
