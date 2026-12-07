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
import { Response } from '@/components/ai-elements/response'

import { GUIDE_SECTIONS } from '../guide-content'

export function IntegrationGuide() {
  return (
    <article lang='zh-CN' className='gmv-doc-guide'>
      {GUIDE_SECTIONS.map((section) => (
        <section
          key={section.id}
          id={section.id}
          className={section.title ? 'gmv-doc-section' : 'gmv-doc-overview'}
        >
          {section.title && <h2>{section.title}</h2>}
          <Response>{section.markdown}</Response>
        </section>
      ))}
    </article>
  )
}
