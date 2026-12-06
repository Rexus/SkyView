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
import org.omg.sysml.lang.sysml.CalculationDefinition;
import org.omg.sysml.lang.sysml.Expression;
import org.omg.sysml.lang.sysml.InvocationExpression;
import org.omg.sysml.lang.sysml.LiteralBoolean;
import org.omg.sysml.lang.sysml.LiteralInteger;
import org.omg.sysml.lang.sysml.LiteralRational;
import org.omg.sysml.lang.sysml.ResultExpressionMembership;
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
        if (request.has("calculation")) {
            boolean failed = false;
            for (var item : diagnostics) {
                var diagnostic = item.getAsJsonObject();
                if (diagnostic.get("severity").getAsString().equals("error") && !diagnostic.has("origin")) failed = true;
            }
            if (failed) result.addProperty("evaluationError", "Fix the model's validation errors before evaluating.");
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

// The editor uses the same Xtext links as validation. Locations use UTF-16
// columns and offsets so they can be consumed directly by the browser editor.
class SkyViewSourceIndex {
    record Location(String file, boolean library, int line, int column) {}
    record Symbol(int id, String name, String qualifiedName, String kind, String documentation, Location location, List<String> types) {}
    record Site(String file, int from, int to, int line, int column, int symbol, boolean isImport, boolean declaration, boolean alias) {}
    record Scope(int from, int to, int owner, List<Integer> symbols) {}
    record Index(List<Symbol> symbols, List<Site> sites, List<Scope> scopes, boolean truncated, boolean referencesIncomplete) {}
    record FileIndex(List<Symbol> symbols, List<Scope> scopes, boolean truncated) {}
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
        projection.addScopes(resources.get(activeFile));
        return new Index(projection.symbols, sites, projection.scopes,
            projection.truncated || projection.referencesIncomplete, projection.referencesIncomplete);
    }

    Index common(String activeFile) {
        ensurePrepared(activeFile);
        return new Index(symbols, sites, List.of(), truncated || referencesIncomplete, referencesIncomplete);
    }

    FileIndex fileIndex(String activeFile) {
        var projection = new SkyViewSourceIndex(this);
        projection.addScopes(resources.get(activeFile));
        return new FileIndex(projection.symbols.subList(symbols.size(), projection.symbols.size()), projection.scopes,
            projection.truncated || projection.referencesIncomplete);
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
        var summary = new SkyViewSourceDelta.Summary(exports == null ? Set.of() : exports, lookups, dependencies,
            SkyViewSourceDelta.hasSyntaxErrors(active) || truncated || referencesIncomplete);
        return new SkyViewSourceDelta.Shard(new Index(symbols, sites, scopes, truncated || referencesIncomplete,
            referencesIncomplete), symbolKeys, summary);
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
    record Delta(Map<String, Shard> files, Shard library) {}

    private final Path library;
    private final Map<String, Resource> resources;
    private final JsonObject request;

    SkyViewSourceDelta(Path library, Map<String, Resource> resources, JsonObject request) {
        this.library = library;
        this.resources = resources;
        this.request = request;
    }

    Delta build() {
        var old = request.getAsJsonObject("previous");
        var changed = new LinkedHashSet<String>();
        var exports = new HashMap<String, Set<String>>();
        boolean uncertain = false;
        for (var entry : request.getAsJsonArray("changed")) {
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
        var updated = new LinkedHashMap<String, Shard>();
        for (var name : resources.keySet()) {
            if (changed.contains(name)) {
                var roots = exports.computeIfAbsent(name, path -> exportedRoots(resources.get(path)));
                updated.put(name, new SkyViewSourceIndex(library, resources, false).shard(name, roots));
            }
        }
        Shard roots = null;
        if (request.get("library").getAsBoolean()) {
            roots = new SkyViewSourceIndex(library, resources, false).shard(resources.keySet().iterator().next(), null);
        }
        return new Delta(updated, roots);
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
