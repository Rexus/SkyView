import { appPath } from './appPath'

export const firstProjectTopic = 'your-first-project'
export const blankLessonName = 'blank-project'
export const practiceFile = 'System.sysml'

export function blankLessonHref(project = '', view = '', lesson = true) {
  const query = new URLSearchParams({ workspace: 'default', project })
  if (lesson) query.set('lesson', blankLessonName)
  if (project) query.set('file', practiceFile)
  if (view) query.set('view', view)
  return appPath('/?' + query)
}

export const isBlankLessonWindow = () => new URLSearchParams(location.search).get('lesson') === blankLessonName
