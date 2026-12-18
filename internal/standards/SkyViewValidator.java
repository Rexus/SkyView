// SkyView MIT-licensed adapter. The unmodified official pilot has its own EPL-2.0 license.
import java.io.*;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.util.*;
import java.util.regex.Pattern;
import com.google.gson.*;
import org.eclipse.emf.common.util.EList;
import org.eclipse.emf.ecore.resource.Resource;
import org.eclipse.emf.ecore.util.EcoreUtil;
import org.eclipse.emf.common.util.URI;
import org.eclipse.xtext.CrossReference;
import org.eclipse.xtext.nodemodel.INode;
import org.eclipse.xtext.nodemodel.util.NodeModelUtils;
import org.eclipse.xtext.resource.EObjectAtOffsetHelper;
import org.eclipse.xtext.resource.IResourceServiceProvider;
import org.eclipse.xtext.resource.XtextResource;
import org.eclipse.xtext.validation.CheckMode;
import org.eclipse.xtext.util.CancelIndicator;
import org.omg.sysml.interactive.SysMLInteractive;
import org.omg.sysml.execution.expressions.ExpressionEvaluator;
import org.omg.sysml.lang.sysml.AllocationUsage;
import org.omg.sysml.lang.sysml.AttributeUsage;
import org.omg.sysml.lang.sysml.CalculationDefinition;
import org.omg.sysml.lang.sysml.ConjugatedPortDefinition;
import org.omg.sysml.lang.sysml.ConnectionUsage;
import org.omg.sysml.lang.sysml.EnumerationUsage;
import org.omg.sysml.lang.sysml.Expression;
import org.omg.sysml.lang.sysml.FeatureReferenceExpression;
import org.omg.sysml.lang.sysml.FeatureValue;
import org.omg.sysml.lang.sysml.InvocationExpression;
import org.omg.sysml.lang.sysml.InterfaceDefinition;
import org.omg.sysml.lang.sysml.InterfaceUsage;
import org.omg.sysml.lang.sysml.ItemDefinition;
import org.omg.sysml.lang.sysml.LiteralBoolean;
import org.omg.sysml.lang.sysml.LiteralInteger;
import org.omg.sysml.lang.sysml.LiteralRational;
import org.omg.sysml.lang.sysml.LiteralString;
import org.omg.sysml.lang.sysml.MetadataDefinition;
import org.omg.sysml.lang.sysml.MetadataUsage;
import org.omg.sysml.lang.sysml.MultiplicityRange;
import org.omg.sysml.lang.sysml.PortDefinition;
import org.omg.sysml.lang.sysml.PortUsage;
import org.omg.sysml.lang.sysml.RequirementVerificationMembership;
import org.omg.sysml.lang.sysml.ResultExpressionMembership;
import org.omg.sysml.lang.sysml.SatisfyRequirementUsage;
import org.omg.sysml.lang.sysml.VerificationCaseDefinition;
import org.omg.sysml.lang.sysml.VerificationCaseUsage;
import org.omg.sysml.lang.sysml.Type;
import org.omg.sysml.lang.sysml.DecisionNode;
import org.omg.sysml.lang.sysml.Feature;
import org.omg.sysml.lang.sysml.Element;
import org.omg.sysml.lang.sysml.Import;
import org.omg.sysml.lang.sysml.Membership;
import org.omg.sysml.lang.sysml.Namespace;
import org.omg.sysml.lang.sysml.OwningMembership;
import org.omg.sysml.util.ElementUtil;
import org.omg.sysml.util.FeatureUtil;
import org.omg.sysml.util.TypeUtil;

public class SkyViewValidator {
    public static void main(String[] args) throws Exception {
        // Reserve stdout for exactly one structured response, including during pilot initialization.
        var output = System.out;
        System.setOut(System.err);
        var request = JsonParser.parseReader(new InputStreamReader(System.in, StandardCharsets.UTF_8)).getAsJsonObject();
        var files = request.getAsJsonObject("files");
        var engine = SysMLInteractive.getInstance();
        engine.setVerbose(false);
        engine.loadLibrary(args[0]);
        var library = Path.of(args[0]).toAbsolutePath().normalize();
        if (request.has("librarySourceIndex")) {
            String name = request.get("librarySourceIndex").getAsString();
            var file = library.resolve(name).normalize();
            if (!file.startsWith(library)) throw new IllegalArgumentException("Invalid library path");
            // Get the existing loaded library resource from the pilot's resource set.
            var anchor = engine.createResource(Path.of("snapshot", "anchor.sysml").toAbsolutePath().toString());
            var source = anchor.getResourceSet().getResource(URI.createFileURI(file.toString()), true);
            var index = new SkyViewSourceIndex(library, Map.of(name, source), true);
            output.println(new Gson().toJson(index.build(name)));
            return;
        }
        var resources = new LinkedHashMap<String, Resource>();
        var sources = new LinkedHashMap<String, String>();
        // Parse and index the complete project before resolving any reference, regardless of filename order.
        for (var entry : files.entrySet()) {
            String source = entry.getValue().getAsString();
            Resource resource = engine.createResource(Path.of("snapshot", entry.getKey()).toAbsolutePath().toString());
            resource.load(new ByteArrayInputStream(source.getBytes(StandardCharsets.UTF_8)), Map.of("ENCODING", "UTF-8"));
            engine.addInputResource(resource);
            engine.addResourceToIndex(resource);
            resources.put(entry.getKey(), resource);
            sources.put(entry.getKey(), source);
        }
        if (request.has("sourceDelta")) {
            var delta = new SkyViewSourceDelta(library, resources, request.getAsJsonObject("sourceDelta"));
            var json = new Gson().toJson(delta.build());
            output.println(json.getBytes(StandardCharsets.UTF_8).length < 8 * 1024 * 1024 ? json : "{\"limited\":true}");
            return;
        }
        if (request.has("sourceIndexes")) {
            var gson = new Gson();
            var shared = new SkyViewSourceIndex(library, resources, false);
            var names = request.getAsJsonArray("sourceIndexes");
            var common = gson.toJsonTree(shared.common(names.get(0).getAsString()));
            int remaining = 8 * 1024 * 1024 - 4096 - gson.toJson(common).getBytes(StandardCharsets.UTF_8).length;
            var indexedFiles = new JsonObject();
            for (var entry : names) {
                String name = entry.getAsString();
                if (remaining <= 0) break;
                var json = gson.toJsonTree(shared.fileIndex(name));
                remaining -= gson.toJson(json).getBytes(StandardCharsets.UTF_8).length + name.length() * 6 + 4;
                if (remaining < 0) break;
                indexedFiles.add(name, json);
            }
            var result = new JsonObject();
            if (indexedFiles.size() > 0) result.add("common", common);
            result.add("files", indexedFiles);
            output.println(gson.toJson(result));
            return;
        }
        SkyViewSourceIndex.Index sourceIndex = null;
        if (request.has("sourceIndex")) {
            var index = new SkyViewSourceIndex(library, resources, false);
            sourceIndex = index.build(request.get("sourceIndex").getAsString());
            if (!request.has("validate")) {
                output.println(new Gson().toJson(sourceIndex));
                return;
            }
        }
        var diagnostics = new JsonArray();
        for (var entry : resources.entrySet()) {
            Resource resource = entry.getValue();
            var validator = IResourceServiceProvider.Registry.INSTANCE.getResourceServiceProvider(resource.getURI()).getResourceValidator();
            for (var issue : validator.validate(resource, CheckMode.ALL, CancelIndicator.NullImpl)) {
                if (issue.getSeverity().toString().equals("IGNORE")) continue;
                var d = new JsonObject();
                d.addProperty("file", entry.getKey());
                d.addProperty("severity", issue.getSeverity().toString().toLowerCase(Locale.ROOT));
                d.addProperty("message", issue.getMessage());
                d.addProperty("code", issue.getCode());
                d.addProperty("line", issue.getLineNumber());
                d.addProperty("column", issue.getColumn());
                d.addProperty("source", "Official SysML pilot");
                String source = sources.get(entry.getKey());
                if (issue.getOffset() != null && issue.getLength() != null) {
                    int start = Math.max(0, Math.min(source.length(), issue.getOffset()));
                    int end = Math.max(start, Math.min(source.length(), start + issue.getLength()));
                    var range = new JsonObject();
                    range.addProperty("start", source.substring(0, start).getBytes(StandardCharsets.UTF_8).length);
                    range.addProperty("end", source.substring(0, end).getBytes(StandardCharsets.UTF_8).length);
                    d.add("range", range);
                }
                diagnostics.add(d);
            }
        }
        // Native failures already explain an invalid model; avoid cascading checks on unresolved elements.
        boolean nativeErrors = false;
        for (var d : diagnostics) if (d.getAsJsonObject().get("severity").getAsString().equals("error")) nativeErrors = true;
        if (!nativeErrors) {
            supplement(resources, sources, diagnostics);
        }
        var result = new JsonObject();
        result.add("diagnostics", diagnostics);
        result.addProperty("filesChecked", resources.size());
        if (sourceIndex != null) result.add("index", new Gson().toJsonTree(sourceIndex));
        boolean projectErrors = false;
        if (request.has("realizations") || request.has("calculation")) {
            for (var item : diagnostics) {
                var diagnostic = item.getAsJsonObject();
                if (!diagnostic.has("origin") && diagnostic.get("severity").getAsString().equals("error")) {
                    projectErrors = true;
                    break;
                }
            }
        }
        if (request.has("realizations")) {
            var extraction = new SkyViewRealizations(resources, sources);
            if (!projectErrors) extraction.collect();
            result.add("realizations", new Gson().toJsonTree(extraction.result()));
        }
        if (request.has("calculation")) {
            if (projectErrors) result.addProperty("evaluationError", "Fix the model's validation errors before evaluating.");
            else evaluateCalculation(engine, resources, request.getAsJsonObject("calculation"), result);
        }
        output.println(new Gson().toJson(result));
    }

    static void evaluateCalculation(SysMLInteractive engine, Map<String, Resource> resources,
            JsonObject request, JsonObject result) {
        String name = request.get("name").getAsString();
        var resource = resources.get(request.get("file").getAsString());
        var target = engine.resolve(name);
        if (!(target instanceof CalculationDefinition) || target.eResource() != resource) {
            result.addProperty("evaluationError", "Select a calculation definition declared in this file.");
            return;
        }
        var arguments = new ArrayList<String>();
        for (var arg : request.getAsJsonArray("arguments")) {
            if (arg.getAsJsonPrimitive().isBoolean()) arguments.add(arg.getAsString());
            else arguments.add(new java.math.BigDecimal(arg.getAsString()).toPlainString());
        }
        var invocation = engine.process("calc { " + name + "(" + String.join(", ", arguments) + ") }", false);
        if (invocation.hasErrors()) {
            result.addProperty("evaluationError", invocation.toString().strip());
            return;
        }
        var calc = (Type)((Namespace)invocation.getRootElement()).getOwnedMember().getFirst();
        var expression = (Expression)TypeUtil.getFeatureByMembershipIn(calc, ResultExpressionMembership.class);
        try {
            var values = new CalculationEvaluator().evaluate(expression, null);
            if (values != null && values.size() == 1) {
                switch (values.getFirst()) {
                    case LiteralBoolean v -> { result.addProperty("value", v.isValue()); return; }
                    case LiteralInteger v -> { result.addProperty("value", v.getValue()); return; }
                    case LiteralRational v -> {
                        if (Double.isFinite(v.getValue())) { result.addProperty("value", v.getValue()); return; }
                    }
                    default -> { }
                }
            }
            result.addProperty("evaluationError", "The pilot did not return one finite numeric or Boolean value.");
        } catch (EvaluationUnavailable e) {
            result.addProperty("evaluationError", e.getMessage());
        } catch (RuntimeException e) {
            result.addProperty("evaluationError", "The official pilot could not evaluate this invocation.");
        }
    }

    private static final class CalculationEvaluator extends ExpressionEvaluator {
        @Override
        public EList<Element> evaluateExpression(Expression expression, Element target, Element... arguments) {
            // Pilot argument binding takes ownership of expressions. Keep values held by the
            // surrounding calculation available to later predicates and indexed reads.
            var actuals = arguments.clone();
            for (int i = 0; i < actuals.length; i++) {
                if (actuals[i] instanceof Expression argument && argument.eContainer() != null) {
                    actuals[i] = EcoreUtil.copy(argument);
                }
            }
            return super.evaluateExpression(expression, target, actuals);
        }

        @Override
        public EList<Element> evaluateInvocation(InvocationExpression invocation, Element target) {
            var values = super.evaluateInvocation(invocation, target);
            var function = invocation.getFunction();
            if (function != null && "IntegerFunctions::sum".equals(function.getQualifiedName())
                    && ElementUtil.isStandardLibraryElement(function)
                    && (values == null || values.size() != 1 || !(values.getFirst() instanceof LiteralInteger))) {
                // An unevaluated standard sum can otherwise be consumed as a value by equality.
                throw new EvaluationUnavailable("The official pilot could not evaluate IntegerFunctions::sum to one integer.");
            }
            return values;
        }
    }

    private static final class EvaluationUnavailable extends RuntimeException {
        EvaluationUnavailable(String message) {
            super(message);
        }
    }

    // OMG SysML 2.0 clauses 8.3.7 and 8.3.17. The pinned pilot leaves these
    // constraints as TODOs. Inspect resolved native elements, never source patterns.
    static void supplement(Map<String, Resource> resources, Map<String, String> sources, JsonArray diagnostics) {
        var elements = new ArrayList<org.eclipse.emf.ecore.EObject>();
        var names = new IdentityHashMap<Resource, String>();
        for (var entry : resources.entrySet()) {
            names.put(entry.getValue(), entry.getKey());
            entry.getValue().getAllContents().forEachRemaining(elements::add);
        }
        var incoming = new IdentityHashMap<org.omg.sysml.lang.sysml.Feature, Set<org.omg.sysml.lang.sysml.Succession>>();
        var outgoing = new IdentityHashMap<org.omg.sysml.lang.sysml.Feature, Set<org.omg.sysml.lang.sysml.Succession>>();
        for (var element : elements) {
            if (element instanceof org.omg.sysml.lang.sysml.Succession succession) {
                var source = succession.getSourceFeature();
                if (source != null) outgoing.computeIfAbsent(source, k -> new HashSet<>()).add(succession);
                if (source instanceof DecisionNode && succession.getConnectorEnd().size() == 2) {
                    var targetEnd = succession.getConnectorEnd().get(1);
                    // The decision context supplies 0..1 when the source omits target multiplicity.
                    // The pilot stores an explicit connector-end range on the owned cross feature.
                    for (var owned : targetEnd.getOwnedElement()) {
                        if (!(owned instanceof Feature cross)) continue;
                        var multiplicity = cross.getMultiplicity();
                        if (multiplicity == null || NodeModelUtils.getNode(multiplicity) == null) continue;
                        var range = FeatureUtil.getMultiplicityRangeOf(multiplicity);
                        if (range == null || !range.hasBounds(0, 1)) {
                            addRuleDiagnostic(multiplicity, "validateDecisionNodeOutgoingSuccessions",
                                "An outgoing succession from a decision node must have target multiplicity 0..1.",
                                names, sources, diagnostics);
                        }
                    }
                }
                for (var target : succession.getTargetFeature()) incoming.computeIfAbsent(target, k -> new HashSet<>()).add(succession);
            }
        }
        for (var element : elements) {
            if (element instanceof org.omg.sysml.lang.sysml.AttributeDefinition || element instanceof org.omg.sysml.lang.sysml.AttributeUsage) {
                var type = (org.omg.sysml.lang.sysml.Type) element;
                String code = element instanceof org.omg.sysml.lang.sysml.AttributeDefinition ? "validateAttributeDefinitionFeatures" : "validateAttributeUsageFeatures";
                for (var feature : type.getFeature()) {
                    if (!feature.isComposite()) continue;
                    boolean library = feature.eResource() != null && !names.containsKey(feature.eResource());
                    String name = String.valueOf(feature.getQualifiedName());
                    var d = addRuleDiagnostic(element, code,
                        library ? "Official standard library inherits a composite attribute feature: " + name + " (OMG SYSML21-19)."
                                : "Attribute features must be non-composite (referential): " + name + ".",
                        names, sources, diagnostics);
                    if (d != null && library) {
                        d.addProperty("origin", "standard-library");
                        d.addProperty("source", "Official library issue");
                    }
                }
            }
            String code = null;
            if (element instanceof DecisionNode && incoming.getOrDefault(element, Set.of()).size() > 1) code = "validateDecisionNodeIncomingSuccessions";
            if (element instanceof org.omg.sysml.lang.sysml.ForkNode && incoming.getOrDefault(element, Set.of()).size() > 1) code = "validateForkNodeIncomingSuccessions";
            if (element instanceof org.omg.sysml.lang.sysml.JoinNode && outgoing.getOrDefault(element, Set.of()).size() > 1) code = "validateJoinNodeOutgoingSuccessions";
            if (element instanceof org.omg.sysml.lang.sysml.MergeNode && outgoing.getOrDefault(element, Set.of()).size() > 1) code = "validateMergeNodeOutgoingSuccessions";
            if (code != null) addRuleDiagnostic(element, code, code.contains("Incoming") ? "This control node may have at most one incoming succession." : "This control node may have at most one outgoing succession.", names, sources, diagnostics);
        }
    }

    static JsonObject addRuleDiagnostic(org.eclipse.emf.ecore.EObject element, String code, String message,
            Map<Resource,String> names, Map<String,String> sources, JsonArray diagnostics) {
        var node = NodeModelUtils.findActualNodeFor(element);
        String name = names.get(element.eResource());
        if (node == null || name == null) return null; // No authored element in this project.
        String source = sources.get(name);
        int start = Math.min(source.length(), Math.max(0, node.getOffset()));
        int end = Math.min(source.length(), start + node.getLength());
        var d = new JsonObject();
        d.addProperty("file", name); d.addProperty("severity", "error");
        d.addProperty("message", message); d.addProperty("code", code);
        d.addProperty("line", node.getStartLine());
        int lineStart = source.lastIndexOf('\n', Math.max(0, start - 1)) + 1;
        d.addProperty("column", start - lineStart + 1);
        d.addProperty("source", "OMG SysML rule");
        var range = new JsonObject();
        range.addProperty("start", source.substring(0,start).getBytes(StandardCharsets.UTF_8).length);
        range.addProperty("end", source.substring(0,end).getBytes(StandardCharsets.UTF_8).length);
        d.add("range",range); diagnostics.add(d); return d;
    }
}

// Read the model's resolved metadata without invoking expressions or
// extracting annotations from source text.
class SkyViewRealizations {
    record Location(String file, int line, int column) {}
    record Endpoint(String role, String qualifiedName, List<String> chain, String file, String kind, String owner,
        List<String> types) {}
    record Field(String file, int line, int column, String name, String qualifiedName, String kind, String type, boolean required) {}
    record Fields(List<Field> fields, List<String> issues) {}
    record Member(String file, int line, int column, String name, String qualifiedName, String kind, String direction, String type,
        String typeKind, List<Field> fields, List<String> fieldIssues) {}
    record Payload(List<Member> members, List<String> issues) {}
    record Subject(String file, int line, int column, String name, String qualifiedName, String kind,
        String owner, List<String> types, String direction, List<Endpoint> endpoints, List<Member> payload, List<String> payloadIssues) {}
    record Relation(String file, int line, int column, String kind, String qualifiedName, String owner,
        boolean negated, List<Endpoint> endpoints) {}
    record Value(String kind, String value) {}
    record Entry(String type, Location metadata, Location definition, Subject element, Map<String, Value> properties) {}
    record Extraction(List<Entry> annotations, JsonArray problems, List<Relation> relationships, JsonArray relationshipIssues) {}

    private static final String family = "SkyViewAaC::";
    private static final Set<String> scalarFieldTypes = Set.of("ScalarValues::Boolean", "ScalarValues::Integer",
        "ScalarValues::Real", "ScalarValues::String");
    private final Map<String, Resource> resources;
    private final Map<String, String> sources;
    private final Map<Resource, String> projectNames = new IdentityHashMap<>();
    private final List<Entry> annotations = new ArrayList<>();
    private final JsonArray problems = new JsonArray();
    private final Set<Element> anchors = Collections.newSetFromMap(new IdentityHashMap<>());
    private final List<Element> candidates = new ArrayList<>();
    private final List<Relation> relationships = new ArrayList<>();
    private final JsonArray relationshipIssues = new JsonArray();

    SkyViewRealizations(Map<String, Resource> resources, Map<String, String> sources) {
        this.resources = resources;
        this.sources = sources;
        resources.forEach((name, resource) -> projectNames.put(resource, name));
    }

    Extraction result() { return new Extraction(annotations, problems, relationships, relationshipIssues); }

    void collect() {
        for (var resource : resources.values()) {
            var contents = resource.getAllContents();
            while (contents.hasNext()) {
                var object = contents.next();
                if (object instanceof ConnectionUsage || object instanceof SatisfyRequirementUsage || object instanceof RequirementVerificationMembership) {
                    candidates.add((Element)object);
                }
                if (!(object instanceof MetadataUsage metadata) || metadata.eIsProxy() || location(metadata) == null) continue;
                if (!(metadata.getMetadataDefinition() instanceof MetadataDefinition definition) || definition.eIsProxy()) continue;
                String type = qualifiedName(definition);
                if (type != null && type.startsWith(family)) {
                    collect(metadata, definition, type);
                } else if (TypeUtil.getSupertypesOf(definition).stream().map(SkyViewRealizations::qualifiedName)
                        .anyMatch(name -> name != null && name.startsWith(family))) {
                    problem(metadata, "unsupportedRealizationClassifier", "Use a directly supported realization metadata definition.");
                }
            }
        }
        if (problems.isEmpty()) collectRelationships();
    }

    private void collect(MetadataUsage metadata, MetadataDefinition definition, String type) {
        var metadataLocation = location(metadata);
        var definitionLocation = location(definition);
        var typings = metadata.getOwnedTyping().stream().filter(typing -> !typing.isImplied()).toList();
        if (typings.size() != 1 || typings.getFirst().getType() != definition) {
            problem(metadata, "unsupportedRealizationClassifier", "Use one explicitly typed realization metadata definition.");
            return;
        }
        if (definitionLocation == null) {
            problem(metadata, "unknownRealizationDefinition", "Realization metadata must resolve to the library source in this project snapshot.");
            return;
        }
        var subjects = metadata.getAnnotatedElement();
        if (subjects.size() != 1) {
            problem(metadata, "ambiguousRealizationSubject", "Realization metadata must annotate exactly one named project element.");
            return;
        }
        var element = subjects.getFirst();
        var subject = subject(element, type.equals(family + "Core::InterfaceBinding"));
        if (subject == null) {
            problem(metadata, "unsupportedRealizationSubject", "Realization metadata needs a named project element and resolved allocation endpoints.");
            return;
        }

        var fields = new TreeMap<String, Value>();
        boolean invalid = false;
        for (var owned : metadata.getOwnedMember()) {
            if (!(owned instanceof Feature field) || location(field) == null) continue;
            var redefinitions = field.getOwnedRedefinition();
            if (redefinitions.size() != 1 || !(redefinitions.getFirst().getRedefinedFeature() instanceof AttributeUsage property)
                    || property.eIsProxy() || property.getOwningType() != definition || property.getDeclaredName() == null) {
                problem(field, "unknownRealizationProperty", "A realization field must directly redefine one property of its metadata definition.");
                invalid = true;
                continue;
            }
            var name = property.getDeclaredName();
            var value = value(field);
            if (value == null) {
                problem(field, "unsupportedRealizationValue", "Realization property " + name + " needs one explicit string literal or resolved enumeration value.");
                invalid = true;
            } else if (fields.putIfAbsent(name, value) != null) {
                problem(field, "duplicateRealizationProperty", "Realization property " + name + " was specified more than once.");
                invalid = true;
            }
        }
        if (!invalid) {
            annotations.add(new Entry(type, metadataLocation, definitionLocation, subject, fields));
            anchors.add(element);
            if (element.getOwner() instanceof Type owner) anchors.add(owner);
            if (element instanceof Feature feature) {
                feature.getOwnedTyping().stream().map(typing -> typing.getType())
                    .filter(target -> location(target) != null).forEach(anchors::add);
            }
        }
    }

    private static Value value(Feature field) {
        var relationships = field.getOwnedRelationship().stream().filter(FeatureValue.class::isInstance)
            .map(FeatureValue.class::cast).toList();
        if (relationships.size() != 1) return null;
        var binding = relationships.getFirst();
        if (binding.isDefault() || binding.isInitial()) return null;
        var expression = binding.getValue();
        if (expression instanceof LiteralString literal && literal.getValue() != null) {
            return new Value("string", literal.getValue());
        }
        if (expression instanceof FeatureReferenceExpression reference && reference.getReferent() instanceof EnumerationUsage enumeration
                && enumeration.getEnumerationDefinition() != null && !enumeration.getEnumerationDefinition().eIsProxy()
                && enumeration.getEnumerationDefinition().getEnumeratedValue().contains(enumeration)) {
            var name = qualifiedName(enumeration);
            if (name != null) return new Value("enumeration", name);
        }
        return null;
    }

    private Subject subject(Element element, boolean interfaceBinding) {
        var location = location(element);
        var name = qualifiedName(element);
        if (location == null || name == null || element.getDeclaredName() == null) return null;
        String direction = null;
        List<String> types = List.of();
        if (element instanceof Feature feature) {
            var flow = feature.getDirection();
            if (flow != null) direction = flow.getLiteral();
            types = feature.getType().stream().map(SkyViewRealizations::qualifiedName)
                .filter(Objects::nonNull).distinct().sorted().toList();
        } else if (element instanceof Type type) {
            types = type.getOwnedSpecialization().stream().filter(specialization -> !specialization.isImplied())
                .map(specialization -> qualifiedName(specialization.getGeneral())).filter(Objects::nonNull).distinct().sorted().toList();
        }
        List<Endpoint> endpoints = null;
        if (element instanceof AllocationUsage allocation) {
            endpoints = connectorEndpoints(allocation);
            if (endpoints.isEmpty()) return null;
        }
        var payload = interfaceBinding ? payload(element) : new Payload(List.of(), List.of());
        return new Subject(location.file(), location.line(), location.column(), element.getDeclaredName(), name,
            element.eClass().getName(), qualifiedName(element.getOwner()), types, direction, endpoints, payload.members(), payload.issues());
    }

    private Payload payload(Element element) {
        if (!(element instanceof PortDefinition || element instanceof PortUsage
                || element instanceof InterfaceDefinition || element instanceof InterfaceUsage)) {
            return new Payload(List.of(), List.of("Select a port or interface definition or usage for a typed payload."));
        }
        var type = (Type)element;
        if (type instanceof ConjugatedPortDefinition || type.isConjugated()) {
            return new Payload(List.of(), List.of("Conjugated port and interface payloads are unsupported."));
        }
        var contexts = new ArrayList<Type>();
        contexts.add(type);
        if (type instanceof Feature usage) {
            var typings = usage.getOwnedTyping().stream().filter(typing -> !typing.isImplied()).toList();
            if (!typings.isEmpty()) {
                var definition = typings.getFirst().getType();
                if (typings.size() != 1 || !(definition instanceof PortDefinition || definition instanceof InterfaceDefinition)
                        || !authored(definition) || definition instanceof ConjugatedPortDefinition || definition.isConjugated()) {
                    return new Payload(List.of(), List.of("Use one direct, non-conjugated port or interface definition from the project."));
                }
                contexts.add(definition);
            }
        }
        var owned = new LinkedHashSet<Feature>();
        contexts.forEach(context -> context.getOwnedFeature().stream().filter(this::authored).forEach(owned::add));
        var issues = new LinkedHashSet<String>();
        for (var context : contexts) {
            if (context.getFeature().stream().anyMatch(feature -> authored(feature) && !owned.contains(feature)
                    && (feature.getDirection() != null || feature instanceof PortUsage))) {
                issues.add("Inherited payload members beyond the directly selected definition are unsupported.");
            }
        }
        var members = new ArrayList<Member>();
        var names = new HashSet<String>();
        for (var field : owned) {
            if (field.getDirection() == null) {
                if (field instanceof PortUsage) issues.add("Nested ports are outside the immediate payload shape.");
                continue;
            }
            var member = payloadMember(field);
            if (member == null) {
                issues.add("Payload member " + field.getName() + " needs a named, directly typed item or attribute with a single value.");
            } else if (!names.add(member.name())) {
                issues.add("Payload member name " + member.name() + " is ambiguous in this interface.");
            } else {
                members.add(member);
                issues.addAll(member.fieldIssues());
            }
        }
        return new Payload(members, List.copyOf(issues));
    }

    private Member payloadMember(Feature feature) {
        // A part is also an ItemUsage in the metamodel but is not a data member.
        String kind = feature.eClass().getName();
        if (!(kind.equals("ItemUsage") || kind.equals("AttributeUsage")) || feature.getDeclaredName() == null
                || feature.isDerived() || feature.getOwnedSubsetting().stream().anyMatch(subsetting -> !subsetting.isImplied())
                || !feature.getOwnedRedefinition().isEmpty() || feature.getOwnedFeature().stream().anyMatch(this::authored)
                || feature.getOwnedRelationship().stream().anyMatch(FeatureValue.class::isInstance)) return null;
        var source = location(feature);
        var name = qualifiedName(feature);
        var typings = feature.getOwnedTyping().stream().filter(typing -> !typing.isImplied()).toList();
        if (source == null || name == null || typings.size() != 1) return null;
        var target = typings.getFirst().getType();
        var type = qualifiedName(target);
        if (type == null) return null;
        if (type.startsWith("ScalarValues::") && (!scalarFieldTypes.contains(type)
                || target.eResource() == null || projectNames.containsKey(target.eResource()))) return null;
        var multiplicity = feature.getMultiplicity();
        if (multiplicity != null && authored(multiplicity)) {
            if (multiplicity.getOwner() != feature) return null;
            var range = FeatureUtil.getMultiplicityRangeOf(multiplicity);
            if (range == null || !range.hasBounds(1, 1)) return null;
        }
        var fields = target instanceof ItemDefinition item ? recordFields(item) : new Fields(null, List.of());
        return new Member(source.file(), source.line(), source.column(), feature.getDeclaredName(), name,
            kind, feature.getDirection().getLiteral(), type, target.eClass().getName(), fields.fields(), fields.issues());
    }

    private Fields recordFields(ItemDefinition item) {
        var name = qualifiedName(item);
        if (!item.eClass().getName().equals("ItemDefinition") || !authored(item)) {
            return new Fields(List.of(), List.of("Payload type " + name + " must be a directly declared item definition in this project."));
        }
        var owned = new LinkedHashSet<Feature>();
        item.getOwnedFeature().stream().filter(this::recordFeature).forEach(owned::add);
        var issues = new ArrayList<String>();
        if (item.getFeature().stream().anyMatch(feature -> recordFeature(feature) && !owned.contains(feature))) {
            issues.add("Payload type " + name + " has inherited fields outside its declared record shape.");
        }
        var fields = new ArrayList<Field>();
        var names = new HashSet<String>();
        for (var feature : owned) {
            var field = recordField(feature, name, issues);
            if (field == null) continue;
            if (names.add(field.name())) fields.add(field);
            else issues.add("Payload type " + name + " has an ambiguous field named " + field.name() + ".");
        }
        return new Fields(issues.isEmpty() ? fields : List.of(), issues);
    }

    private boolean recordFeature(Feature feature) {
        return !(feature instanceof MetadataUsage) && authored(feature);
    }

    private Field recordField(Feature feature, String record, List<String> issues) {
        String name = qualifiedName(feature);
        String label = name == null ? "An unnamed member of " + record : "Payload field " + name;
        var typings = feature.getOwnedTyping().stream().filter(typing -> !typing.isImplied()).toList();
        if (!(feature instanceof AttributeUsage) || feature.getDirection() != null || feature.getDeclaredName() == null
                || !feature.getOwnedRedefinition().isEmpty() || name == null) {
            issues.add(label + " must be a named, non-directed attribute declared on this item definition.");
            return null;
        }
        if (feature.isDerived() || feature.getOwnedRelationship().stream().anyMatch(FeatureValue.class::isInstance)
                || feature.getOwnedFeature().stream().anyMatch(this::recordFeature)) {
            issues.add(label + " has a computed, defaulted, or nested shape outside the record contract.");
            return null;
        }
        var target = typings.size() == 1 ? typings.getFirst().getType() : null;
        var type = qualifiedName(target);
        if (type == null || !scalarFieldTypes.contains(type) || target.eResource() == null || projectNames.containsKey(target.eResource())) {
            issues.add(label + " needs one directly resolved standard Boolean, Integer, Real, or String type.");
            return null;
        }
        if (!(feature.getMultiplicity() instanceof MultiplicityRange multiplicity) || !authored(multiplicity) || multiplicity.getOwner() != feature
                || !(multiplicity.getUpperBound() instanceof LiteralInteger upper) || upper.getValue() != 1) {
            issues.add(label + " needs a directly declared literal multiplicity of [1] or [0..1].");
            return null;
        }
        // Pilot exposes an explicit single-value [1] as just the upper bound.
        var lower = multiplicity.getLowerBound();
        if (lower != null && (!(lower instanceof LiteralInteger literal) || (literal.getValue() != 0 && literal.getValue() != 1))) {
            issues.add(label + " needs a directly declared literal multiplicity of [1] or [0..1].");
            return null;
        }
        var source = location(feature);
        return new Field(source.file(), source.line(), source.column(), feature.getDeclaredName(), name,
            feature.eClass().getName(), type, !(lower instanceof LiteralInteger literal) || literal.getValue() == 1);
    }

    private void collectRelationships() {
        var requirements = Collections.newSetFromMap(new IdentityHashMap<Element, Boolean>());
        for (var relation : candidates) {
            if (!authored(relation)) continue;
            if (relation instanceof ConnectionUsage connector) {
                if (!anchors.contains(connector) && !anchors.contains(connector.getOwner())
                        && connector.getRelatedFeature().stream().noneMatch(this::touchesAnchor)) continue;
                var ends = connectorEndpoints(connector);
                if (ends.isEmpty()) {
                    relationshipProblem(connector, "A realization connector needs two directly resolved endpoints.");
                } else {
                    addRelationship(connector, connector, connector.eClass().getName(), false, ends);
                }
            } else if (relation instanceof SatisfyRequirementUsage satisfy) {
                var subject = satisfy.getSatisfyingFeature();
                var requirement = satisfy.getSatisfiedRequirement();
                if (!anchors.contains(satisfy.getOwner()) && !touchesAnchor(subject) && !touchesAnchor(requirement)) continue;
                var source = endpoint("satisfyingFeature", subject);
                var target = endpoint("satisfiedRequirement", requirement);
                if (requirement == satisfy || source == null || target == null) {
                    relationshipProblem(satisfy, "A realization satisfaction needs a resolved satisfying feature and a referenced requirement.");
                } else {
                    requirements.add(requirement);
                    addRelationship(satisfy, satisfy, "SatisfyRequirementUsage", satisfy.isNegated(), List.of(source, target));
                }
            }
        }
        for (var relation : candidates) {
            if (!(relation instanceof RequirementVerificationMembership verification)) continue;
            // A membership is an owned relationship, rather than its owner's
            // owned member. Read its owning related element to get the objective.
            var objective = verification.getOwningRelatedElement();
            var container = objective == null ? null : objective.getOwner();
            Element owner = null;
            Feature subject = null;
            if (container instanceof VerificationCaseUsage test && test.getObjectiveRequirement() == objective) {
                owner = test;
                subject = test.getSubjectParameter();
            } else if (container instanceof VerificationCaseDefinition test && test.getObjectiveRequirement() == objective) {
                owner = test;
                subject = test.getSubjectParameter();
            }
            var verified = verification.getVerifiedRequirement();
            if (!requirements.contains(verified) && !touchesAnchor(verified) && !touchesAnchor(owner) && !caseSubjectTouchesAnchor(subject)) continue;
            var declaration = authored(verification) ? verification : verification.getOwnedRequirement();
            if (!authored(declaration)) continue;
            var source = endpoint("verificationCase", owner);
            var target = endpoint("verifiedRequirement", verified);
            if (verified == verification.getOwnedRequirement() || source == null || target == null) {
                relationshipProblem(declaration, "A realization verification needs a named case and a referenced requirement.");
            } else {
                addRelationship(declaration, verification, "RequirementVerificationMembership", false, List.of(source, target));
            }
        }
    }

    private boolean caseSubjectTouchesAnchor(Feature subject) {
        if (subject == null) return false;
        return subject.getOwnedTyping().stream().anyMatch(typing -> touchesAnchor(typing.getType()))
            || subject.getOwnedRelationship().stream().anyMatch(relationship -> relationship instanceof FeatureValue value
                && value.getValue() instanceof FeatureReferenceExpression reference && touchesAnchor(reference.getReferent()));
    }

    private boolean touchesAnchor(Element element) {
        return endpointChain(element).stream().anyMatch(endpoint -> anchors.contains(endpoint) || anchors.contains(endpoint.getOwner())
            || endpoint instanceof Feature feature && feature.getOwnedTyping().stream().anyMatch(typing -> anchors.contains(typing.getType())));
    }

    private List<Endpoint> connectorEndpoints(ConnectionUsage connector) {
        if (connector.getConnectorEnd().size() != 2 || connector.getTargetFeature().size() != 1) return List.of();
        var source = endpoint("source", connector.getSourceFeature());
        var target = endpoint("target", connector.getTargetFeature().getFirst());
        return source == null || target == null ? List.of() : List.of(source, target);
    }

    private static List<? extends Element> endpointChain(Element element) {
        if (element == null || element.eIsProxy()) return List.of();
        if (element instanceof Feature feature && !feature.getChainingFeature().isEmpty()) return feature.getChainingFeature();
        return List.of(element);
    }

    private void addRelationship(Element declaration, Element relation, String kind, boolean negated, List<Endpoint> endpoints) {
        var source = location(declaration);
        var owner = relation instanceof RequirementVerificationMembership membership ? membership.getOwningRelatedElement() : relation.getOwner();
        relationships.add(new Relation(source.file(), source.line(), source.column(), kind, qualifiedName(relation),
            qualifiedName(owner), negated, endpoints));
    }

    private Endpoint endpoint(String role, Element element) {
        if (element == null || element.eIsProxy()) return null;
        var chain = endpointChain(element);
        var names = chain.stream().map(SkyViewRealizations::qualifiedName).toList();
        if (names.stream().anyMatch(Objects::isNull)) return null;
        var last = chain.getLast();
        List<String> types = last instanceof Feature feature
            ? feature.getOwnedTyping().stream().filter(typing -> !typing.isImplied())
                .map(typing -> qualifiedName(typing.getType())).filter(Objects::nonNull).distinct().sorted().toList()
            : List.of();
        return new Endpoint(role, names.getLast(), names, projectNames.get(last.eResource()),
            last.eClass().getName(), qualifiedName(last.getOwner()), types);
    }

    private static String qualifiedName(Element element) {
        return element == null || element.eIsProxy() ? null : element.getQualifiedName();
    }

    private boolean authored(Element element) {
        return element != null && !element.eIsProxy() && projectNames.containsKey(element.eResource()) && NodeModelUtils.getNode(element) != null;
    }

    private Location location(Element element) {
        if (!authored(element)) return null;
        var node = NodeModelUtils.getNode(element);
        var position = NodeModelUtils.getLineAndColumn(node, node.getOffset());
        return new Location(projectNames.get(element.eResource()), position.getLine(), position.getColumn());
    }

    private void problem(Element element, String code, String message) {
        var diagnostic = SkyViewValidator.addRuleDiagnostic(element, code, message, projectNames, sources, problems);
        if (diagnostic != null) diagnostic.addProperty("source", "SkyView realization metadata");
    }

    private void relationshipProblem(Element element, String message) {
        var diagnostic = SkyViewValidator.addRuleDiagnostic(element, "unsupportedRealizationRelationship", message, projectNames, sources, relationshipIssues);
        if (diagnostic != null) diagnostic.addProperty("source", "SkyView realization relationships");
    }
}

// The editor uses the same Xtext links as validation. Locations use UTF-16
// columns and offsets so they can be consumed directly by the browser editor.
class SkyViewSourceIndex {
    record Location(String file, boolean library, int line, int column) {}
    record Symbol(int id, String name, String qualifiedName, String kind, String documentation, Location location, List<String> types) {}
    record Site(String file, int from, int to, int line, int column, int symbol, boolean isImport, boolean declaration, boolean alias) {}
    record Scope(int from, int to, int owner, List<Integer> symbols) {}
    record Declaration(String name, String qualifiedName, String kind, boolean relationship, int line, int column) {}
    record Index(List<Symbol> symbols, List<Site> sites, List<Scope> scopes, boolean truncated, boolean referencesIncomplete,
        List<Declaration> authored, boolean authoredTruncated) {}
    record FileIndex(List<Symbol> symbols, List<Scope> scopes, boolean truncated, List<Declaration> authored, boolean authoredTruncated) {}
    record NameToken(String text, int start, int end) {}
    private static final Pattern qualifiedTokens = Pattern.compile(
        "(?s)(\\s+|/\\*.*?\\*/|//[^\\r\\n]*)|(::)|('(?:[^'\\\\]|\\\\.)*'|[\\p{L}_][\\p{L}\\p{N}_]*)|.");

    private final Path library;
    private final Map<String, Resource> resources;
    private final Map<Resource, String> projectNames;
    private final Map<Element, Integer> identities = new IdentityHashMap<>();
    private final List<Symbol> symbols = new ArrayList<>();
    private final List<Site> sites;
    private final List<Scope> scopes = new ArrayList<>();
    private List<String> symbolKeys;
    private Set<String> dependencies;
    private Set<String> lookups;
    private boolean prepared;
    private boolean truncated;
    private boolean referencesIncomplete;
    private boolean authoredTruncated;

    SkyViewSourceIndex(Path library, Map<String, Resource> resources, boolean libraryDocument) {
        this.library = library;
        this.resources = resources;
        this.projectNames = new IdentityHashMap<>();
        this.sites = new ArrayList<>();
        if (!libraryDocument) resources.forEach((name, resource) -> projectNames.put(resource, name));
    }

    private SkyViewSourceIndex(SkyViewSourceIndex shared) {
        this.library = shared.library;
        this.resources = shared.resources;
        this.projectNames = shared.projectNames;
        this.sites = shared.sites;
        this.identities.putAll(shared.identities);
        this.symbols.addAll(shared.symbols);
        this.truncated = shared.truncated;
        this.referencesIncomplete = shared.referencesIncomplete;
    }

    Index build(String activeFile) {
        ensurePrepared(activeFile);
        var projection = new SkyViewSourceIndex(this);
        var active = resources.get(activeFile);
        projection.addScopes(active);
        var authored = projection.authoredDeclarations(active);
        return new Index(projection.symbols, sites, projection.scopes,
            projection.truncated || projection.referencesIncomplete, projection.referencesIncomplete, authored, projection.authoredTruncated);
    }

    Index common(String activeFile) {
        ensurePrepared(activeFile);
        return new Index(symbols, sites, List.of(), truncated || referencesIncomplete, referencesIncomplete, null, false);
    }

    FileIndex fileIndex(String activeFile) {
        var projection = new SkyViewSourceIndex(this);
        var active = resources.get(activeFile);
        projection.addScopes(active);
        var authored = projection.authoredDeclarations(active);
        return new FileIndex(projection.symbols.subList(symbols.size(), projection.symbols.size()), projection.scopes,
            projection.truncated || projection.referencesIncomplete, authored, projection.authoredTruncated);
    }

    private void ensurePrepared(String activeFile) {
        if (!prepared) {
            prepare(resources.get(activeFile));
            prepared = true;
        }
    }

    private void prepare(Resource active) {
        collectFiles(resources);
        collectLibrary(active);
    }

    private void collectFiles(Map<String, Resource> selected) {
        var helper = new EObjectAtOffsetHelper();
        for (var entry : selected.entrySet()) {
            var resource = (XtextResource) entry.getValue();
            if (resource.getParseResult() == null) continue;
            var root = resource.getParseResult().getRootNode();
            for (INode node : root.getAsTreeIterable()) {
                if (!(node.getGrammarElement() instanceof CrossReference)) continue;
                if (sites.size() >= 20000) { referencesIncomplete = true; break; }
                var owner = NodeModelUtils.findActualSemanticObjectFor(node);
                var resolved = helper.getCrossReferencedElement(node);
                if (resolved instanceof Element element) rememberDependency(element);
                boolean alias = resolved instanceof Membership member && !(member instanceof OwningMembership);
                if (resolved instanceof Membership member && !member.eIsProxy()) resolved = member.getMemberElement();
                addReference(entry.getKey(), root, node, resolved instanceof Element element ? element : null, owner instanceof Import, alias);
            }
        }
        for (var entry : selected.entrySet()) {
            var contents = new ArrayList<org.eclipse.emf.ecore.EObject>();
            entry.getValue().getAllContents().forEachRemaining(contents::add);
            contents.forEach(object -> {
                if (!(object instanceof Element element) || element.eIsProxy()) return;
                var name = nameNode(element);
                int id = symbol(element);
                if (id != 0 && name != null) {
                    if (sites.size() >= 20000) referencesIncomplete = true;
                    else {
                        var at = NodeModelUtils.getLineAndColumn(name, name.getOffset());
                        sites.add(new Site(entry.getKey(), name.getOffset(), name.getEndOffset(), at.getLine(), at.getColumn(), id, false, true, false));
                    }
                }
            });
        }
    }

    private void collectLibrary(Resource active) {
        for (var resource : List.copyOf(active.getResourceSet().getResources())) {
            if (projectNames.containsKey(resource)) continue;
            for (var object : resource.getContents()) {
                if (object instanceof Namespace root) {
                    for (var member : root.getOwnedMember()) {
                        if (member instanceof Namespace) symbol(member);
                    }
                }
            }
        }
    }

    SkyViewSourceDelta.Shard shard(String name, Set<String> exports) {
        symbolKeys = new ArrayList<>();
        dependencies = new LinkedHashSet<>();
        lookups = new LinkedHashSet<>();
        var active = resources.get(name);
        if (exports == null) {
            collectLibrary(active);
        } else {
            collectFiles(Map.of(name, active));
            addScopes(active);
        }
        dependencies.remove(name);
        var authored = exports == null ? null : authoredDeclarations(active);
        var summary = new SkyViewSourceDelta.Summary(exports == null ? Set.of() : exports, lookups, dependencies,
            SkyViewSourceDelta.hasSyntaxErrors(active) || truncated || referencesIncomplete);
        return new SkyViewSourceDelta.Shard(new Index(symbols, sites, scopes, truncated || referencesIncomplete,
            referencesIncomplete, authored, authoredTruncated), symbolKeys, summary);
    }

    // Include authored declarations even when the editor cannot offer a name.
    // Implicit memberships and expressions within a declaration have no coverage of their own.
    private List<Declaration> authoredDeclarations(Resource active) {
        if (!projectNames.containsKey(active) || SkyViewSourceDelta.hasSyntaxErrors(active)) return null;
        var result = new ArrayList<Declaration>();
        var contents = active.getAllContents();
        while (contents.hasNext()) {
            if (!(contents.next() instanceof Element element) || element.eIsProxy() || element.eContainer() == null
                || element instanceof Membership) continue;
            var type = element.eClass();
            var kind = type.getName();
            var name = nameNode(element);
            // Named requirements and case usages are expressions in the native metamodel.
            if (name == null && element instanceof Expression) continue;
            boolean relationship = type.getEAllSuperTypes().stream().anyMatch(base ->
                base.getName().equals("Connector") || base.getName().equals("Dependency"))
                || kind.equals("Dependency");
            if (name == null && !(element instanceof Namespace) && !relationship && !(element instanceof Import)
                && !kind.equals("Comment") && !kind.equals("Documentation") && !kind.equals("TextualRepresentation")) continue;
            var node = NodeModelUtils.getNode(element);
            if (node == null || node.getLength() == 0 || NodeModelUtils.findActualSemanticObjectFor(node) != element) continue;
            if (result.size() >= 5000) {
                authoredTruncated = true;
                break;
            }
            var at = NodeModelUtils.getLineAndColumn(node, node.getOffset());
            result.add(new Declaration(element.escapedName(), element.getQualifiedName(), kind, relationship,
                at.getLine(), at.getColumn()));
        }
        return result;
    }

    private void addScopes(Resource active) {
        var contents = new ArrayList<org.eclipse.emf.ecore.EObject>();
        active.getAllContents().forEachRemaining(contents::add);
        for (var object : contents) {
            if (scopes.size() >= 2500) {
                truncated = true;
                break;
            }
            if (!(object instanceof Namespace namespace) || namespace.eIsProxy()) continue;
            var node = NodeModelUtils.getNode(namespace);
            if (node == null) continue;
            var candidates = new LinkedHashSet<Integer>();
            // Resolving a member can change the pilot's derived EMF lists.
            for (var member : List.copyOf(namespace.getOwnedMembership())) addCandidate(candidates, member);
            for (var member : List.copyOf(namespace.getImportedMembership())) addCandidate(candidates, member);
            scopes.add(new Scope(node.getOffset(), node.getEndOffset(), symbol(namespace), List.copyOf(candidates)));
        }
    }

    private void addReference(String file, INode root, INode node, Element target, boolean imported, boolean alias) {
        // The pilot usually returns one cross-reference for a complete qualified name.
        // Record each spelled segment at its own range, using native ownership for qualifiers.
        var tokens = new ArrayList<NameToken>();
        var text = node.getText();
        if (lookups != null) {
            var observed = qualifiedTokens.matcher(text);
            while (observed.find()) {
                if (observed.group(3) != null) lookups.add(SkyViewSourceDelta.nameKey(observed.group(3)));
            }
        }
        var matcher = qualifiedTokens.matcher(text);
        boolean expectsName = true;
        while (matcher.find()) {
            if (matcher.group(1) != null) continue;
            if (matcher.group(3) != null && expectsName) {
                tokens.add(new NameToken(matcher.group(), matcher.start(), matcher.end()));
                expectsName = false;
            } else if (matcher.group(2) != null && !expectsName) {
                expectsName = true;
            } else {
                tokens.clear();
                break;
            }
        }
        if (expectsName || tokens.isEmpty()) {
            int start = text.length() - text.stripLeading().length();
            int end = start + text.strip().length();
            if (end > start) addSite(file, root, node.getTotalOffset() + start, node.getTotalOffset() + end, target, imported, alias);
            return;
        }
        for (int i = tokens.size() - 1; i >= 0; i--) {
            var token = tokens.get(i);
            addSite(file, root, node.getTotalOffset() + token.start(), node.getTotalOffset() + token.end(), target, imported,
                i == tokens.size() - 1 && alias);
            if (target == null || target.eIsProxy() || i == 0) continue;
            var owner = target.getOwningNamespace();
            String previous = tokens.get(i - 1).text();
            target = owner != null && (previous.equals(owner.escapedName()) || previous.equals(owner.getDeclaredShortName())) ? owner : null;
        }
    }

    private void addSite(String file, INode root, int from, int to, Element element, boolean imported, boolean alias) {
        if (sites.size() >= 20000) {
            referencesIncomplete = true;
            return;
        }
        var position = NodeModelUtils.getLineAndColumn(root, from);
        sites.add(new Site(file, from, to, position.getLine(), position.getColumn(), element == null ? 0 : symbol(element), imported, false, alias));
    }

    private void addCandidate(Set<Integer> candidates, Membership member) {
        rememberDependency(member);
        if (candidates.size() >= 250) { truncated = true; return; }
        var element = member.getMemberElement();
        int id = element == null ? 0 : symbol(element);
        if (id != 0) candidates.add(id);
    }

    private int symbol(Element element) {
        if (element.eIsProxy()) return 0;
        rememberDependency(element);
        var known = identities.get(element);
        if (known != null) return known;
        var name = element.effectiveName();
        if (name == null || name.isBlank() || name.length() > 500) return 0;
        if (symbols.size() >= 10000) { referencesIncomplete = true; return 0; }
        var qualified = element.getQualifiedName();
        if (qualified != null && qualified.length() > 1200) qualified = name;
        var documentation = element.getDocumentation().stream().findFirst().map(doc -> doc.getBody()).orElse("");
        if (documentation.length() > 400) documentation = documentation.substring(0, 400) + "…";
        int id = symbols.size() + 1;
        var escaped = element.escapedName();
        var types = element instanceof Feature feature ? feature.getType().stream()
            .peek(this::rememberDependency)
            .map(type -> type.getQualifiedName()).filter(Objects::nonNull).limit(8).toList() : List.<String>of();
        symbols.add(new Symbol(id, escaped == null ? name : escaped, qualified, element.eClass().getName(), documentation.strip(), location(element), types));
        if (symbolKeys != null) symbolKeys.add(symbolKey(element));
        identities.put(element, id);
        return id;
    }

    private void rememberDependency(Element element) {
        if (dependencies == null || element.eIsProxy()) return;
        String file = projectNames.get(element.eResource());
        if (file != null) dependencies.add(file);
    }

    private String symbolKey(Element element) {
        var resource = element.eResource();
        if (resource == null) return "";
        String fragment = EcoreUtil.getURI(element).fragment();
        if (fragment == null || fragment.isEmpty() || fragment.equals("/-1")) return "";
        String file = projectNames.get(resource);
        if (file != null) return "project:" + file + "#" + fragment;
        String path = resource.getURI().toFileString();
        if (path == null) return "";
        var source = Path.of(path).toAbsolutePath().normalize();
        return source.startsWith(library) ? "library:" + library.relativize(source) + "#" + fragment : "";
    }

    private INode nameNode(Element element) {
        for (String name : List.of("declaredName", "declaredShortName")) {
            var feature = element.eClass().getEStructuralFeature(name);
            if (feature == null || element.eGet(feature) == null) continue;
            var nodes = NodeModelUtils.findNodesForFeature(element, feature);
            if (!nodes.isEmpty()) return nodes.getFirst();
        }
        return null;
    }

    private Location location(Element element) {
        var resource = element.eResource();
        var node = nameNode(element);
        if (resource == null || node == null) return null;
        var position = NodeModelUtils.getLineAndColumn(node, node.getOffset());
        var projectName = projectNames.get(resource);
        if (projectName != null) return new Location(projectName, false, position.getLine(), position.getColumn());
        var file = resource.getURI().toFileString();
        if (file == null) return null;
        var path = Path.of(file).toAbsolutePath().normalize();
        if (!path.startsWith(library) || !(file.endsWith(".kerml") || file.endsWith(".sysml"))) return null;
        return new Location(library.relativize(path).toString().replace(File.separatorChar, '/'), true, position.getLine(), position.getColumn());
    }
}

// Select changed resources and their readers using native resolution and the
// names consulted by the previous source projection, including unresolved lookups.
class SkyViewSourceDelta {
    record Summary(Set<String> exports, Set<String> lookups, Set<String> dependencies, boolean uncertain) {}
    record Shard(SkyViewSourceIndex.Index index, List<String> keys, Summary summary) {}
    record Delta(Map<String, JsonElement> files, JsonElement library, List<String> remaining, Boolean limited) {}
    private static final int RESPONSE_BUDGET = 8 * 1024 * 1024 - 4096;

    private final Path library;
    private final Map<String, Resource> resources;
    private final JsonObject request;

    SkyViewSourceDelta(Path library, Map<String, Resource> resources, JsonObject request) {
        this.library = library;
        this.resources = resources;
        this.request = request;
    }

    Delta build() {
        var gson = new Gson();
        var exports = new HashMap<String, Set<String>>();
        var names = new ArrayList<String>();
        if (request.has("remaining")) {
            request.getAsJsonArray("remaining").forEach(name -> names.add(name.getAsString()));
        } else {
            var affected = affectedResources(exports);
            for (String name : resources.keySet()) if (affected.contains(name)) names.add(name);
        }
        int pageSize = request.has("pageSize") ? request.get("pageSize").getAsInt() : 0;
        int remainingBytes = RESPONSE_BUDGET;
        if (pageSize > 0) remainingBytes -= gson.toJson(names).getBytes(StandardCharsets.UTF_8).length;
        JsonElement roots = null;
        if (request.get("library").getAsBoolean()) {
            roots = gson.toJsonTree(new SkyViewSourceIndex(library, resources, false).shard(resources.keySet().iterator().next(), null));
            remainingBytes -= gson.toJson(roots).getBytes(StandardCharsets.UTF_8).length;
            if (remainingBytes < 0) return new Delta(null, null, null, true);
        }
        var updated = new LinkedHashMap<String, JsonElement>();
        for (String name : names) {
            var rootsForName = exports.computeIfAbsent(name, path -> exportedRoots(resources.get(path)));
            var shard = gson.toJsonTree(new SkyViewSourceIndex(library, resources, false).shard(name, rootsForName));
            remainingBytes -= gson.toJson(shard).getBytes(StandardCharsets.UTF_8).length
                + gson.toJson(name).getBytes(StandardCharsets.UTF_8).length + 2;
            if (remainingBytes < 0) {
                if (pageSize == 0 || updated.isEmpty()) return new Delta(null, null, null, true);
                break;
            }
            updated.put(name, shard);
            if (pageSize > 0 && updated.size() == pageSize) break;
        }
        return new Delta(updated, roots, pageSize == 0 ? null : names.subList(updated.size(), names.size()), null);
    }

    private Set<String> affectedResources(Map<String, Set<String>> exports) {
        var prior = request.get("previous");
        var old = prior == null || prior.isJsonNull() ? new JsonObject() : prior.getAsJsonObject();
        var requested = request.get("changed");
        var changes = requested == null || requested.isJsonNull() ? new JsonArray() : requested.getAsJsonArray();
        var changed = new LinkedHashSet<String>();
        boolean uncertain = false;
        for (var entry : changes) {
            String name = entry.getAsString();
            changed.add(name);
            if (old.has(name)) {
                var previous = old.getAsJsonObject(name);
                uncertain |= previous.get("uncertain").getAsBoolean();
            }
            var resource = resources.get(name);
            if (resource != null) {
                var roots = exportedRoots(resource);
                exports.put(name, roots);
                uncertain |= hasSyntaxErrors(resource);
            }
        }
        for (var name : resources.keySet()) {
            if (uncertain || !old.has(name)) changed.add(name);
        }
        var reverse = new HashMap<String, List<String>>();
        var lookups = new HashMap<String, List<String>>();
        for (var entry : old.entrySet()) {
            var summary = entry.getValue().getAsJsonObject();
            for (var dep : summary.getAsJsonArray("dependencies")) {
                reverse.computeIfAbsent(dep.getAsString(), unused -> new ArrayList<>()).add(entry.getKey());
            }
            for (var name : summary.getAsJsonArray("lookups")) {
                lookups.computeIfAbsent(name.getAsString(), unused -> new ArrayList<>()).add(entry.getKey());
            }
        }
        var remaining = new ArrayDeque<>(changed);
        while (!remaining.isEmpty()) {
            String name = remaining.removeFirst();
            for (var reader : reverse.getOrDefault(name, List.of())) {
                if (changed.add(reader)) remaining.addLast(reader);
            }
            // Namespace changes can satisfy unresolved lookups, shadow a library,
            // or change what an affected namespace re-exports to another file.
            var roots = new HashSet<String>();
            if (old.has(name)) old.getAsJsonObject(name).getAsJsonArray("exports").forEach(value -> roots.add(value.getAsString()));
            var resource = resources.get(name);
            if (resource != null) roots.addAll(exports.computeIfAbsent(name, unused -> exportedRoots(resource)));
            for (var root : roots) {
                for (var reader : lookups.getOrDefault(root, List.of())) {
                    if (changed.add(reader)) remaining.addLast(reader);
                }
            }
        }
        return changed;
    }

    static boolean hasSyntaxErrors(Resource resource) {
        var parsed = ((XtextResource) resource).getParseResult();
        return parsed == null || parsed.hasSyntaxErrors();
    }

    static String nameKey(String name) {
        if (name.length() >= 2 && name.startsWith("'") && name.endsWith("'")) {
            return name.substring(1, name.length() - 1).replaceAll("\\\\(.)", "$1");
        }
        return name;
    }

    private static Set<String> exportedRoots(Resource resource) {
        var result = new LinkedHashSet<String>();
        for (var object : resource.getContents()) {
            if (object instanceof Namespace root) {
                for (var member : root.getOwnedMembership()) {
                    String name = member.getMemberName();
                    if (name != null) result.add(nameKey(name));
                    String shortName = member.getMemberShortName();
                    if (shortName != null) result.add(nameKey(shortName));
                    var element = member.getMemberElement();
                    if (element != null && !element.eIsProxy() && element.escapedName() != null) result.add(nameKey(element.escapedName()));
                }
            }
        }
        return result;
    }
}
