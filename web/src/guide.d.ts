declare module 'virtual:guide/*' {
  export interface GuidePage {
    name: string
    title: string
    sections: { id: string; title: string }[]
    html: string
  }
  const pages: GuidePage[]
  export default pages
}
