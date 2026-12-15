import { appPath } from './appPath'

export const practiceFile = 'System.sysml'

export type PracticeGoal = { kind: 'part' | 'requirement'; name: string; doc?: string }
export type PracticeAuthoring = { owner: string; goal: PracticeGoal }
type PracticeLesson = { topic: string; title: string; projectName: string; viewTitle: string; goals: PracticeGoal[] }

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
} satisfies Record<string, PracticeLesson>

export type PracticeLessonName = keyof typeof practiceLessons
export const firstProject = practiceLessons['blank-project']
export const requirementsPractice = practiceLessons.requirements
export const practiceLesson = (name: PracticeLessonName): PracticeLesson => practiceLessons[name]

export function practiceLessonHref(lesson: PracticeLessonName | undefined, project = '', view = '') {
  const query = new URLSearchParams({ workspace: 'default', project })
  if (lesson) query.set('lesson', lesson)
  if (project) query.set('file', practiceFile)
  if (view) query.set('view', view)
  return appPath('/?' + query)
}

export function selectedPracticeLesson(): PracticeLessonName | undefined {
  const lesson = new URLSearchParams(location.search).get('lesson')
  if (lesson === 'blank-project' || lesson === 'requirements') return lesson
}
