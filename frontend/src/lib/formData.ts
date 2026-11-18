// formText — значение текстового поля формы; FormData.get отдал бы и файл
export function formText(form: FormData, name: string): string {
  const value = form.get(name)
  return typeof value === 'string' ? value : ''
}
