/** Resolve a workbench route from the deployment's base URL. */
export function appPath(path: string) {
  const base = document.querySelector('base')?.getAttribute('href') ?? '/'
  return base + path.replace(/^\//, '')
}
