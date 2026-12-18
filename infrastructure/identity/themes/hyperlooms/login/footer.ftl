<#macro content>
  <aside class="loom" aria-hidden="true">
    <svg viewBox="0 0 680 600" preserveAspectRatio="xMidYMid slice" fill="none">
      <defs>
        <pattern id="points" patternUnits="userSpaceOnUse" width="21" height="21">
          <circle cx="1" cy="1" r=".75" fill="#e69a74" opacity=".35"/>
        </pattern>
        <linearGradient id="wire" x1="0" y1="0" x2="680" y2="140" gradientUnits="userSpaceOnUse">
          <stop stop-color="#a94019"/><stop offset=".27" stop-color="#ff8138"/>
          <stop offset=".45" stop-color="#ffc993"/><stop offset=".66" stop-color="#ff722e"/>
          <stop offset=".9" stop-color="#ffab62"/><stop offset="1" stop-color="#974217"/>
        </linearGradient>
      </defs>
      <rect width="680" height="600" fill="url(#points)"/>
      <path d="M96 157h11m-5.5 -5.5v11M537 425h11m-5.5 -5.5v11M392 83h11m-5.5 -5.5v11" stroke="#eab999" opacity=".7"/>
      <g stroke="url(#wire)" stroke-width=".95">
        <#list 0..88 as i>
          <#assign a=i/88>
          <path d="M-30 ${(220+a*214)?c} C140 ${(59+425*a)?c} 198 ${(567-410*a)?c} 366 ${(272+31*a)?c} S575 ${(57+337*a)?c} 725 ${(236-142*a)?c}" opacity="${(0.47+0.42*a)?c}"/>
        </#list>
      </g>
    </svg>
    <p>Big ideas.<br><span>Shared power.</span></p>
  </aside>
</#macro>
