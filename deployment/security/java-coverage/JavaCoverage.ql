import java

from File file, int calls, int resolvedCalls, int expressions, int knownTypes
where
  file.isSourceFile() and file.getExtension() = "java" and
  calls = count(Call call | call.getFile() = file) and
  resolvedCalls = count(Call call | call.getFile() = file and exists(call.getCallee())) and
  expressions = count(Expr expression | expression.getFile() = file) and
  knownTypes = count(Expr expression |
    expression.getFile() = file and exists(expression.getType()) and
    not expression.getType() instanceof ErrorType
  )
select file.getRelativePath() as path, calls, resolvedCalls, expressions, knownTypes
