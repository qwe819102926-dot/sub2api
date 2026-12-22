import { apiClient } from './client'
import type { VideoTask } from './videoGeneration'

export interface VideoShot {
  id: string
  name: string
  prompt: string
  duration: number
  aspect_ratio: string
  resolution: '720p' | '1080p'
  asset_id?: string
  asset_ids?: string[]
  image_url?: string
}

export interface VideoProject {
  id: string
  name: string
  revision: number
  shots: VideoShot[]
  updated_at?: string
}

export interface VideoAsset {
  id: string
  name: string
  content_type: string
  size_bytes: number
  created_at: string
}

export interface VideoHistory {
  id: string
  api_key_id: number
  project_id: string | null
  shot_id: string | null
  request: Partial<VideoShot>
  response: VideoTask
  estimated_cost: number
  billed_cost: number | null
  created_at: string
  expires_at: string
}

const root = '/video-workbench'
export const videoWorkbenchAPI = {
  async projects() {
    return (await apiClient.get<VideoProject[]>(`${root}/projects`)).data
  },
  async save(project: VideoProject) {
    return (
      await apiClient.put<VideoProject>(
        `${root}/projects/${project.id}`,
        project,
      )
    ).data
  },
  async deleteProject(id: string) {
    await apiClient.delete(`${root}/projects/${id}`)
  },
  async assets() {
    return (await apiClient.get<VideoAsset[]>(`${root}/assets`)).data
  },
  async upload(file: File) {
    const form = new FormData()
    form.append('file', file)
    return (
      await apiClient.post<VideoAsset>(`${root}/assets`, form, {
        headers: { 'Content-Type': 'multipart/form-data' },
      })
    ).data
  },
  async assetContent(id: string) {
    return (
      await apiClient.get<Blob>(`${root}/assets/${id}/content`, {
        responseType: 'blob',
      })
    ).data
  },
  async deleteAsset(id: string) {
    await apiClient.delete(`${root}/assets/${id}`)
  },
  async history(projectId = '', page = 1) {
    return (
      await apiClient.get<VideoHistory[]>(`${root}/history`, {
        params: { project_id: projectId, page },
      })
    ).data
  },
  async estimate(keyId: number) {
    return (
      await apiClient.get<Record<string, number>>(`${root}/estimate`, {
        params: { key_id: keyId },
      })
    ).data
  },
}
