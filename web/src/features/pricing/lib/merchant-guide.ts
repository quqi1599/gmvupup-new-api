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
import type { TFunction } from 'i18next'

import { getCustomerModelName } from '@/features/gmvupup/customer-models'

import type { PricingModel } from '../types'

export function getMerchantGuide(model: PricingModel, t: TFunction) {
  switch (getCustomerModelName(model)) {
    case 'gpt-image-2.6':
      return {
        title: t('Product photos and posters'),
        description: t(
          'Start with a product photo. Change the background or leave room for a headline.'
        ),
        prompt: t(
          'Use the uploaded product photo to create a square store image on white. Keep the color, proportions, stitching and packaging intact. Center the product, filling 80% of the frame. Use a soft natural shadow and no extra text.'
        ),
      }
    case 'nanobanana-2.1':
    case 'nanobanana-3':
      return {
        title: t('Combine product and scene photos'),
        description: t(
          'Use one photo for the product and another for the setting, lighting or styling.'
        ),
        prompt: t(
          'Place the handbag from photo 1 on the table in photo 2. Keep its shape, color, handle and clasp. Match the perspective and light in photo 2, add a contact shadow and leave the left side clear.'
        ),
      }
    case 'Seedance 2.5':
      return {
        title: t('Animate a product photo'),
        description: t(
          'Start with a product shot. Guide the camera with a first frame, a last frame or a reference clip.'
        ),
        prompt: t(
          'Begin with the uploaded sneaker photo. Hold for two seconds, then slowly move in on the woven upper. End with a close-up of the laces. Keep the color, stitching and sole shape consistent, with no captions.'
        ),
      }
    case 'happywan':
      return {
        title: t('Text to landscape video'),
        description: t(
          'Describe a scene to try an idea without filming. Landscape only, 16:9, 2–45 seconds.'
        ),
        prompt: t(
          'A white ceramic coffee cup sits on a light oak table by a window. Morning light catches a thin curl of steam. Slowly move closer to the glaze in one steady landscape shot. No text or logos.'
        ),
      }
    case 'MiniMax-H3':
      return {
        title: t('Multi-angle product demos'),
        description: t(
          'Show the front, back and details in one 4–15 second clip. Supports 768P and 2K.'
        ),
        prompt: t(
          'Use the front, back and detail photos of the jacket. Open with a full view, move around to show the back and finish on the zipper. Match the fabric and pockets to the photos. Keep the light and background steady.'
        ),
      }
    case 'gemini-3.8-flash':
      return {
        title: t('Turn product photos into scripts'),
        description: t(
          'Upload a photo to outline camera shots and voice-over lines for a product demo.'
        ),
        prompt: t(
          'Based on this tote bag photo, write a 15-second product demonstration in three shots. For each, give duration, framing, action and voice-over. Use visible details only and mark unknown material or capacity for confirmation.'
        ),
      }
    case 'deepseek-v4.1-flash':
      return {
        title: t('Listing titles and selling points'),
        description: t(
          'Turn your specifications into listing titles, feature bullets and customer replies.'
        ),
        prompt: t(
          'Write three listing titles for a 350 ml white ceramic mug with a handle. Focus on the office, breakfast and gifting. Add three short selling points using only the supplied facts. Do not invent performance claims.'
        ),
      }
    default:
      return null
  }
}
