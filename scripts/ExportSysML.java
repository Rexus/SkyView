import java.io.ByteArrayInputStream;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.security.MessageDigest;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import com.google.gson.JsonArray;
import org.eclipse.xtext.resource.IResourceServiceProvider;
import org.eclipse.xtext.util.CancelIndicator;
import org.eclipse.xtext.validation.CheckMode;
import org.omg.sysml.interactive.SysMLInteractive;

/** Validate with the official pilot and export its resolved model for example previews. */
public class ExportSysML {
    public static void main(String[] args) throws Exception {
        if (args.length != 4) {
            throw new IllegalArgumentException("Usage: ExportSysML library source-or-directory package[,package...] output.json");
        }
        var engine = SysMLInteractive.getInstance();
        engine.loadLibrary(args[0]);
        var input = Path.of(args[1]).toAbsolutePath();
        var digest = MessageDigest.getInstance("SHA-256");
        if (Files.isDirectory(input)) {
            var resources = new java.util.ArrayList<org.eclipse.emf.ecore.resource.Resource>();
            try (var walk = Files.walk(input)) {
                for (var source : walk.filter(Files::isRegularFile).filter(p -> p.toString().endsWith(".sysml"))
                        .sorted(java.util.Comparator.comparing(p -> relative(input, p))).toList()) {
                    var data = sourceBytes(source);
                    digest.update(relative(input, source).getBytes(StandardCharsets.UTF_8));
                    digest.update((byte) 0);
                    digest.update(data);
                    digest.update((byte) 0);
                    var resource = engine.createResource(source.toString());
                    resource.load(new ByteArrayInputStream(data), Map.of("ENCODING", "UTF-8"));
                    engine.addInputResource(resource);
                    engine.addResourceToIndex(resource);
                    resources.add(resource);
                }
            }
            for (var resource : resources) {
                var provider = IResourceServiceProvider.Registry.INSTANCE.getResourceServiceProvider(resource.getURI());
                var issues = provider.getResourceValidator().validate(resource, CheckMode.ALL, CancelIndicator.NullImpl);
                for (var issue : issues) {
                    System.err.println(issue);
                    if (issue.getSeverity().name().equals("ERROR")) System.exit(1);
                }
            }
        } else {
            var data = sourceBytes(input);
            var result = engine.process(new String(data, StandardCharsets.UTF_8));
            System.err.println(result);
            if (result.getException() != null || result.hasErrors()) System.exit(1);
            digest.update(data);
        }
        var objects = new LinkedHashMap<String, com.google.gson.JsonElement>();
        for (var scope : args[2].split(",")) {
            var exported = engine.export(scope, List.of());
            if (!(exported instanceof JsonArray json)) {
                throw new IllegalStateException("Native export failed for " + scope + ": " + exported);
            }
            for (var record : json) {
                var id = record.getAsJsonObject().getAsJsonObject("payload").get("@id").getAsString();
                objects.putIfAbsent(id, record);
            }
        }
        var json = new JsonArray();
        objects.values().forEach(json::add);
        var output = Path.of(args[3]);
        Files.createDirectories(output.toAbsolutePath().getParent());
        Files.writeString(output, json.toString());
        Files.writeString(Path.of(args[3] + ".source.sha256"), java.util.HexFormat.of().formatHex(digest.digest()));
    }

    private static String relative(Path root, Path file) {
        return root.relativize(file).toString().replace('\\', '/');
    }

    private static byte[] sourceBytes(Path file) throws java.io.IOException {
        return Files.readString(file).replace("\r\n", "\n").replace("\r", "\n").getBytes(StandardCharsets.UTF_8);
    }
}
