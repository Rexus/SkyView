type KeywordHelp = { description: string; section: string; example?: string }

export const sysmlLanguageSpec = 'https://www.omg.org/spec/SysML/2.0/Language/PDF'

const help = new Map<string, KeywordHelp>([
  ['package', { section: '7.5', description: 'Groups model elements in a namespace. Use `::` to qualify a name with its package.' }],
  ['import', { section: '7.5', description: 'Makes a membership or namespace members available by name. Use `::*` for direct members and `::**` for recursive import.', example: 'import ScalarValues::*;' }],
  ['private import', { section: '7.5', description: 'Makes the imported names available locally without re-exporting them to users of this namespace.', example: 'private import ScalarValues::*;' }],
  ['def', { section: '7.6.2', description: 'Declares a definition that a usage can use as its type.' }],
  ['ref', { section: '7.6.4', description: 'Marks a usage as referential. Its values can exist independently of the containing occurrence.' }],
  ['variation', { section: '7.6.7', description: 'Declares a variation point whose alternatives are modeled as variants.' }],
  ['variant', { section: '7.6.7', description: 'Declares an alternative of the enclosing variation.' }],
  ['subsets', { section: '7.6', description: 'Constrains this feature to take its values from another feature.' }],
  ['redefines', { section: '7.6', description: 'Redefines an inherited feature in the current context.' }],
  ['attribute', { section: '7.7', description: 'Models a descriptive value or property, such as a mass, identifier, or status.' }],
  ['part', { section: '7.11', description: 'Models a component or system in a particular context.', example: 'part wheel : Wheel;' }],
  ['part def', { section: '7.11.2', description: 'Defines a kind of component or system. A part usage can refer to it as its type.', example: 'part def Wheel;' }],
  ['port', { section: '7.12', description: 'Models an interaction point on an occurrence, typically on a part.' }],
  ['port def', { section: '7.12.2', description: 'Defines a kind of interaction point and the features available through it.' }],
  ['connection', { section: '7.13', description: 'Relates occurrences through its ends. Ends can identify parts or their ports.' }],
  ['action', { section: '7.17', description: 'Models behavior that can take inputs and produce outputs.' }],
  ['constraint', { section: '7.20', description: 'Expresses a condition using a Boolean result.' }],
  ['requirement', { section: '7.21', description: 'Specifies a condition that a subject must satisfy.' }],
  ['satisfy', { section: '7.21.4', description: 'Asserts that a particular feature satisfies a requirement.' }],
  ['verify', { section: '7.24', description: 'Identifies a requirement to be checked by a verification case.' }],
])

export const keywordHelp = (keyword: string) => help.get(keyword)
