import { buildGatewayUrl } from './url'
import { MUSE_VIDEO_MODEL } from '@/constants/platforms'

export interface VideoGenerationRequest {
  prompt: string
  duration: number
  aspect_ratio: string
  resolution: '720p' | '1080p'
  image_url?: string
  asset_id?: string
  asset_ids?: string[]
}

export interface VideoShotContext {
  projectId: string
  shotId: string
}

export type VideoTaskStatus =
  'submitting' | 'queued' | 'processing' | 'completed' | 'failed'

export interface VideoTask {
  id: string
  status: VideoTaskStatus
  progress: number
  phase?: string
  error?: string | null
  error_code?: string | null
  video?: { width?: number; height?: number; duration_ms?: number }
}

export class VideoRequestError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly taskId: string | null,
  ) {
    super(message)
  }
}

async function requestVideo(
  path: string,
  apiKey: string,
  signal: AbortSignal,
  payload?: VideoGenerationRequest,
  shot?: VideoShotContext,
) {
  const headers = new Headers({ Authorization: `Bearer ${apiKey}` })
  if (payload) headers.set('Content-Type', 'application/json')
  if (shot) {
    headers.set('X-Video-Project-ID', shot.projectId)
    headers.set('X-Video-Shot-ID', shot.shotId)
  }
  const timeoutMs = payload
    ? 65_000
    : path.endsWith('/content')
      ? 120_000
      : 20_000
  const response = await fetch(buildGatewayUrl(path), {
    method: payload ? 'POST' : 'GET',
    headers,
    body: payload
      ? JSON.stringify({ model: MUSE_VIDEO_MODEL, ...payload })
      : undefined,
    redirect: 'error',
    cache: 'no-store',
    signal: AbortSignal.any([signal, AbortSignal.timeout(timeoutMs)]),
  })

  if (!response.ok) {
    const body = await response.json().catch(() => null)
    const message = body?.error?.message ?? body?.message
    throw new VideoRequestError(
      typeof message === 'string' ? message : `HTTP ${response.status}`,
      response.status,
      response.headers.get('X-Video-Task-Id'),
    )
  }
  return response
}

async function readVideoTask(response: Response): Promise<VideoTask> {
  const task = await response.json()
  if (
    typeof task?.id !== 'string' ||
    !/^task_[a-zA-Z0-9_-]+$/.test(task.id) ||
    !['submitting', 'queued', 'processing', 'completed', 'failed'].includes(
      task.status,
    )
  ) {
    throw new Error('Invalid video task response')
  }
  return task
}

export async function createVideoTask(
  apiKey: string,
  payload: VideoGenerationRequest,
  signal: AbortSignal,
  shot?: VideoShotContext,
) {
  return readVideoTask(
    await requestVideo('/v1/videos', apiKey, signal, payload, shot),
  )
}

export async function getVideoTask(
  apiKey: string,
  taskId: string,
  signal: AbortSignal,
) {
  return readVideoTask(
    await requestVideo(
      `/v1/videos/${encodeURIComponent(taskId)}`,
      apiKey,
      signal,
    ),
  )
}

export async function getVideoContent(
  apiKey: string,
  taskId: string,
  signal: AbortSignal,
) {
  const response = await requestVideo(
    `/v1/videos/${encodeURIComponent(taskId)}/content`,
    apiKey,
    signal,
  )
  return response.blob()
}
