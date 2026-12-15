import { appPath } from './appPath'
import type { DiagramPortConnection } from './diagramConnections'

export const practiceFile = 'System.sysml'

export type PracticeGoal = {
  kind: 'part' | 'requirement' | 'port' | 'use case' | 'verification'
  name: string
  doc?: string
  owner?: string
  definition?: boolean
  type?: string
}
export type PracticeAuthoring = { owner: string; goal: PracticeGoal }
type PracticeLesson = {
  topic: string
  title: string
  projectName: string
  viewTitle: string
  viewScope?: string
  goals: PracticeGoal[]
  satisfaction?: { satisfier: string; requirement: string }
  connection?: DiagramPortConnection & { owner: string; name: string }
  context?: { actor: string; actorType: string; subject: string; subjectPart: string }
  verification?: { requirement: string }
}

export function practiceGoalDefinition(goal: PracticeGoal) {
  return goal.definition ?? (goal.kind === 'requirement')
}

const roomVentilation = 'System::RoomVentilation'
const controller = `${roomVentilation}::controller`
const fan = `${roomVentilation}::fan`
const commandPort = 'System::ControlCommandPort'

// Practice chapters follow the same order as the handbook.
const practiceLessons = {
  'blank-project': {
    topic: 'your-first-project',
    title: 'Your first project',
    projectName: 'Ventilation practice',
    viewTitle: 'Room ventilation',
    goals: [{ kind: 'part', name: 'fan' }],
  },
  requirements: {
    topic: 'system-definition-and-requirements',
    title: 'System definition and requirements',
    projectName: 'Ventilation requirements practice',
    viewTitle: 'Ventilation requirements',
    goals: [
      { kind: 'requirement', name: 'MinimumAirflow', doc: 'The ventilation system shall supply at least 30 litres of fresh air per second while occupied.' },
      { kind: 'requirement', name: 'MaximumSoundLevel', doc: 'The ventilation system shall stay at or below 35 dBA measured one metre away during normal operation.' },
    ],
  },
  context: {
    topic: 'use-cases-and-system-context',
    title: 'Use cases and system context',
    projectName: 'Ventilation context practice',
    viewTitle: 'Ventilation system context',
    goals: [{ kind: 'use case', name: 'requestFreshAir' }],
    context: {
      actor: 'occupant', actorType: 'System::Occupant',
      subject: 'installation', subjectPart: 'System::roomVentilation',
    },
  },
  architecture: {
    topic: 'system-architecture-and-satisfaction',
    title: 'System architecture and satisfaction',
    projectName: 'Ventilation architecture practice',
    viewTitle: 'Ventilation architecture',
    goals: [
      { kind: 'part', name: 'controller', owner: 'System::RoomVentilation' },
      { kind: 'requirement', name: 'airflowTarget', definition: false, type: 'System::MinimumAirflow' },
    ],
    satisfaction: { satisfier: 'System::roomVentilation', requirement: 'System::airflowTarget' },
  },
  'detailed-design': {
    topic: 'detailed-design-and-connections',
    title: 'Detailed design and connections',
    projectName: 'Ventilation detailed design practice',
    viewTitle: 'Fan control wiring',
    viewScope: roomVentilation,
    goals: [
      { kind: 'port', name: 'commandOut', owner: controller, type: commandPort },
      { kind: 'port', name: 'commandIn', owner: fan, type: commandPort },
    ],
    connection: {
      owner: roomVentilation,
      name: 'fanCommand',
      from: { nodeId: controller, portId: `${controller}::commandOut` },
      to: { nodeId: fan, portId: `${fan}::commandIn` },
    },
  },
  verification: {
    topic: 'verification-and-traceability',
    title: 'Verification and traceability',
    projectName: 'Ventilation verification practice',
    viewTitle: 'Airflow verification',
    goals: [{ kind: 'verification', name: 'checkAirflow' }],
    verification: { requirement: 'System::airflowTarget' },
  },
} satisfies Record<string, PracticeLesson>

export type PracticeLessonName = keyof typeof practiceLessons
export const firstProject = practiceLessons['blank-project']
export const requirementsPractice = practiceLessons.requirements
export const contextPractice = practiceLessons.context
export const architecturePractice = practiceLessons.architecture
export const detailedDesignPractice = practiceLessons['detailed-design']
export const verificationPractice = practiceLessons.verification
export const practiceLesson = (name: PracticeLessonName): PracticeLesson => practiceLessons[name]

export function nextPracticeLesson(name: PracticeLessonName): PracticeLessonName | undefined {
  const chapters = Object.keys(practiceLessons) as PracticeLessonName[]
  return chapters[chapters.indexOf(name) + 1]
}

export function practiceLessonHref(lesson: PracticeLessonName | undefined, project = '', view = '') {
  const query = new URLSearchParams({ workspace: 'default', project })
  if (lesson) query.set('lesson', lesson)
  if (project) query.set('file', practiceFile)
  if (view) query.set('view', view)
  return appPath('/?' + query)
}

export function selectedPracticeLesson(): PracticeLessonName | undefined {
  const lesson = new URLSearchParams(location.search).get('lesson')
  if (lesson && Object.hasOwn(practiceLessons, lesson)) return lesson as PracticeLessonName
}
