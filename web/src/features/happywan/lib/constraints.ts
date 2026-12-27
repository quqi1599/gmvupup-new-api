/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { z } from 'zod'

import type { Media, Task } from '../api'

export const settings = z.object({
  prompt: z.string().trim().min(1).max(20000),
  duration: z.number().int().min(2).max(45),
  ratio: z.enum(['9:16', '16:9']),
  resolution: z.enum(['480P', '720P']),
})
export type Values = z.infer<typeof settings>
export function invalidFile(file: File, kind: Media['type']) {
  const extensions = kind === 'image' ? /\.(png|jpe?g|webp)$/i : /\.(mp4|mov)$/i
  return (
    !extensions.test(file.name) ||
    file.size === 0 ||
    file.size > (kind === 'video' ? 200 : 30) * 1_000_000
  )
}
export function createRequest(values: Values, video: Media, image?: Media) {
  return {
    model: 'happywan',
    prompt: values.prompt.trim(),
    metadata: {
      duration: values.duration,
      ratio: values.ratio,
      resolution: values.resolution,
      audio: false,
      reference_task_type: 'reference',
      media: [
        ...(image ? [{ type: 'reference_image', url: image.url }] : []),
        { type: 'reference_video', url: video.url },
      ],
    },
  }
}
export function estimate(
  s: number,
  output: number,
  quality: Values['resolution']
) {
  return (s + output) * (quality === '480P' ? 0.29 : 0.58)
}
export function state(task: Task) {
  const status = task.status.toLowerCase()
  if (['completed', 'success', 'succeeded'].includes(status)) return 'completed'
  if (
    ['failed', 'failure', 'canceled', 'cancelled', 'expired'].includes(status)
  ) {
    return 'failed'
  }
  if (['in_progress', 'running', 'processing'].includes(status)) {
    return 'running'
  }
  if (['queued', 'pending', 'submitted', 'not_start'].includes(status)) {
    return 'queued'
  }
  return 'unknown'
}
export function active(task: Task) {
  return !['completed', 'failed'].includes(state(task))
}
export function delayed(task: Task) {
  return Boolean(
    active(task) &&
    task.created_at &&
    Date.now() / 1000 - task.created_at >= 600
  )
}
