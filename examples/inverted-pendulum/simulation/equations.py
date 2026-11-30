"""Project and execute the scalar calculations used by the pendulum example."""
import math
import operator


# Native block usages select the definitions. Inputs here are the runner's positional ABI.
INPUTS = {
    'Plant::pivotInertia': 'rodMass centerOfMass',
    'Plant::equivalentMass': 'totalMass massMoment inertia angle',
    'Plant::cartBias': 'velocity angle angularVelocity massMoment inertia gravity cartDamping pivotDamping',
    'Plant::linearAcceleration': 'totalForce biasForce effectiveMass',
    'Plant::angularAcceleration': 'linearAcceleration angle angularVelocity massMoment inertia gravity pivotDamping',
    'Actuator::rate': 'command appliedForce timeConstant',
    'Controller::swingUp': 'angle angularVelocity position velocity inertia massMoment gravity energyGain centeringGain velocityGain',
    'Controller::swingForce': 'targetAcceleration biasForce effectiveMass',
    'Controller::capture': 'uprightError angularVelocity captureAngle captureSpeed',
    'Controller::release': 'uprightError releaseAngle',
    'Controller::updateMode': 'previousMode measurementValid captureReady releaseReady',
    'Controller::kickActive': 'elapsed kickDuration',
    'Controller::balance': 'position velocity uprightError angularVelocity estimatedForce positionGain velocityGain '
                           'angleGain angularRateGain appliedForceGain',
}
OPERATIONS = {
    ('+', 2): operator.add, ('-', 2): operator.sub, ('-', 1): operator.neg,
    ('*', 2): operator.mul, ('/', 2): operator.truediv, ('^', 2): operator.pow,
    ('<', 2): operator.lt, ('>', 2): operator.gt, ('==', 2): operator.eq, ('and', 2): operator.and_,
    ('TrigFunctions::sin', 1): math.sin, ('TrigFunctions::cos', 1): math.cos,
}


def project_calculations(named, obj, children):
    def expression(node, inputs):
        kind = node['@type']
        if kind == 'LiteralInteger':
            return int(node['value'])
        if kind == 'LiteralRational':
            number = float(node['value'])
            if math.isfinite(number):
                return number
        if kind == 'FeatureReferenceExpression':
            target = obj(node['referent'])
            if target['@id'] in inputs:
                return inputs[target['@id']]
            # The pilot references anonymous branch expressions for lazy operators.
            if not target.get('qualifiedName') and target['@type'] in (
                'OperatorExpression', 'LiteralInteger', 'LiteralRational',
            ):
                return expression(target, inputs)
        if kind in ('OperatorExpression', 'InvocationExpression'):
            operation = node.get('operator') if kind == 'OperatorExpression' else obj(node['function']).get('qualifiedName')
            args = [expression(obj(arg), inputs) for arg in node['argument']]
            if (operation, len(args)) in OPERATIONS or (operation, len(args)) == ('if', 3):
                return [operation, *args]
        raise ValueError(f'Unsupported native calculation expression: {kind}')

    projected = {}
    for usage, signature in INPUTS.items():
        target = named['PendulumControl::Blocks::' + usage]
        definition, = [obj(ref) for ref in target['type'] if obj(ref)['@type'] == 'CalculationDefinition']
        values = children(definition)
        inputs = {value['@id']: value['declaredName'] for value in values if value.get('direction') == 'in'}
        if list(inputs.values()) != signature.split():
            raise ValueError(f'Calculation inputs changed for {usage}')
        result, = [value for value in values if value.get('direction') == 'out']
        feature, = [obj(ref) for ref in result['ownedRelationship'] if obj(ref)['@type'] == 'FeatureValue']
        projected[usage] = {'model': definition['qualifiedName'], 'inputs': list(inputs.values()),
                            'expression': expression(obj(feature['value']), inputs)}
    return projected


def compile_calculations(projected):
    def compile_expression(expression, parameters):
        if isinstance(expression, (int, float)) and math.isfinite(expression):
            return lambda _: expression
        if isinstance(expression, str):
            index = parameters[expression]
            return lambda values: values[index]
        operation, *args = expression
        if operation == 'if' and len(args) == 3:
            condition, yes, no = (compile_expression(arg, parameters) for arg in args)
            return lambda values: yes(values) if condition(values) else no(values)
        command = OPERATIONS[operation, len(args)]
        left = compile_expression(args[0], parameters)
        if len(args) == 1:
            return lambda values: command(left(values))
        right = compile_expression(args[1], parameters)
        if operation == 'and':
            return lambda values: left(values) and right(values)
        return lambda values: command(left(values), right(values))

    def bind(usage, signature):
        entry = projected[usage]
        if entry['inputs'] != signature.split():
            raise ValueError(f'Calculation binding changed for {usage}')
        calculate = compile_expression(entry['expression'], {name: i for i, name in enumerate(entry['inputs'])})
        return lambda *values: calculate(values)

    return {usage: bind(usage, signature) for usage, signature in INPUTS.items()}
