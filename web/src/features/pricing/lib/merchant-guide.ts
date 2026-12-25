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
        title: t('Product photos to short videos'),
        description: t(
          'Use text, product photos, keyframes or a reference video. 9:16 or 16:9, 2–45 seconds.'
        ),
        prompt: t(
          'Keep the cup and handle consistent with the product photo. Slowly move toward the glaze and catch the steam in soft morning light. No captions.'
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
        title: t('Break down a product video'),
        description: t(
          'Extract shot order, product details and camera moves. Short MP4 samples tested up to 70 MB.'
        ),
        prompt: t(
          'List the time range, product, lighting, framing and camera direction for each shot. Then write a prompt to recreate the sequence. Flag uncertain details.'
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
