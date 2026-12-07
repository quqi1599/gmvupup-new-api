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
import { marked } from 'marked'

import guideMarkdown from '../../../public/gmvupup/docs/guide.md?raw'

export const GUIDE_MARKDOWN_PATH = '/gmvupup/docs/guide.md'
export const GUIDE_MARKDOWN = guideMarkdown

type GuideSection = {
  id: string
  title?: string
  markdown: string
}

function readGuideSections(markdown: string): GuideSection[] {
  let section: GuideSection = { id: 'overview', markdown: '' }
  const sections = [section]

  for (const token of marked.lexer(markdown)) {
    if (token.type === 'heading' && token.depth === 1) continue

    if (token.type === 'heading' && token.depth === 2) {
      section = {
        id: `guide-section-${sections.length}`,
        title: token.text,
        markdown: '',
      }
      sections.push(section)
      continue
    }

    section.markdown += token.raw
  }

  return sections
}

export const GUIDE_SECTIONS = readGuideSections(GUIDE_MARKDOWN)
