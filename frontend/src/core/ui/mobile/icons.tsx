import Svg, { Circle, Ellipse, G, Path, Rect } from "react-native-svg";
// Solar artwork by 480 Design, via @iconify-json/solar 1.2.18.
// https://www.figma.com/community/file/1166831539721848736
// CC BY 4.0: https://creativecommons.org/licenses/by/4.0/
// Selected glyphs converted to JSX with stronger secondary tones for small controls.
// Adapted for react-native-svg.
type Props = { size: number; color: string };
export const ShieldCheck = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M21 11.9914C21 11.4234 21 10.8996 21 10.4167C21 7.21907 21 5.62028 20.6225 5.08241C20.245 4.54454 18.7417 4.02996 15.7351 3.00079L15.1623 2.80472C13.595 2.26824 12.8114 2 12 2C11.1886 2 10.405 2.26824 8.83772 2.80472L8.26491 3.00079C5.25832 4.02996 3.75503 4.54454 3.37752 5.08241C3 5.62028 3 7.21907 3 10.4167C3 10.8996 3 11.4234 3 11.9914C3 17.6294 7.23896 20.3655 9.89856 21.5273C10.62 21.8424 10.9807 22 12 22C13.0193 22 13.38 21.8424 14.1014 21.5273C16.761 20.3655 21 17.6294 21 11.9914Z"
        opacity=".75"
      />
      <Path strokeLinejoin="round" d="M9.5 12.4L10.9286 14L14.5 10" />
    </G>
  </Svg>
);
export const Plus = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M4 11.9998L20 11.9998" />
      <Path d="M12.0204 3.99997L12.0205 20.0003" opacity=".75" />
    </G>
  </Svg>
);
export const X = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M19.0068 5L5.00684 19" opacity=".75" />
      <Path d="M19 19L5 5" />
    </G>
  </Svg>
);
export const Menu = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M20 7L4 7" />
      <Path d="M20 12L4 12" opacity=".75" />
      <Path d="M20 17L4 17" />
    </G>
  </Svg>
);
export const Search = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.9">
      <Circle cx="11.5" cy="11.5" r="9.5" />
      <Path d="M18.2168 18.2178L21.9994 22.0004" />
    </G>
  </Svg>
);
export const Folder = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M18 10L13 10" opacity=".75" />
      <Path d="M11 4L10.4497 3.44975C10.1763 3.17633 10.0396 3.03961 9.89594 2.92051C9.27652 2.40704 8.51665 2.09229 7.71557 2.01738C7.52976 2 7.33642 2 6.94975 2C6.06722 2 5.62595 2 5.25839 2.06935C3.64031 2.37464 2.37464 3.64031 2.06935 5.25839C2 5.62595 2 6.06722 2 6.94975V14C2 17.7712 2 19.6569 3.17157 20.8284C4.34315 22 6.22876 22 10 22H14C17.7712 22 19.6569 22 20.8284 20.8284C22 19.6569 22 17.7712 22 14V11.7979C22 9.16554 22 7.84935 21.2305 6.99383C21.1598 6.91514 21.0849 6.84024 21.0062 6.76946C20.1506 6 18.8345 6 16.2021 6H15.8284C14.6747 6 14.0979 6 13.5604 5.84678C13.2651 5.7626 12.9804 5.64471 12.7121 5.49543C12.2237 5.22367 11.8158 4.81578 11 4Z" />
    </G>
  </Svg>
);
export const Boxes = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M17.5777 4.43152L15.5777 3.38197C13.8221 2.46066 12.9443 2 12 2C11.0557 2 10.1779 2.46066 8.42229 3.38197L6.42229 4.43152C4.27063 5.56066 3.19479 6.12523 2.5974 7.13974C2 8.15425 2 9.41667 2 11.9415V12.0585C2 14.5833 2 15.8458 2.5974 16.8603C3.19479 17.8748 4.27063 18.4393 6.42229 19.5685L8.42229 20.618C10.1779 21.5393 11.0557 22 12 22C12.9443 22 13.8221 21.5393 15.5777 20.618L17.5777 19.5685C19.7294 18.4393 20.8052 17.8748 21.4026 16.8603C22 15.8458 22 14.5833 22 12.0585V11.9415C22 9.41667 22 8.15425 21.4026 7.13974C20.8052 6.12523 19.7294 5.56066 17.5777 4.43152Z" />
      <Path
        d="M12 12L3 7.5M12 12V21.5M12 12L16.5 9.75L17 9.5M21 7.5L17 9.5M17 9.5V13M17 9.5L7.5 4.5"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const TerminalIcon = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <Path
      d="M4 5l7 7-7 7M12 19h8"
      stroke={color}
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth={1.7}
    />
  </Svg>
);
export const ArrowLeft = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G
      fill="none"
      stroke={color}
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
    >
      <Path d="M20 12H4" opacity=".75" />
      <Path d="M10 6L4 12L10 18" />
    </G>
  </Svg>
);
export const ArrowUp = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G
      fill="none"
      stroke={color}
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
    >
      <Path d="M12 20V4" opacity=".75" />
      <Path d="M18 10L12 4L6 10" />
    </G>
  </Svg>
);
export const Square = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M12 22C7.28595 22 4.92893 22 3.46447 20.5355C2 19.0711 2 16.714 2 12C2 7.28595 2 4.92893 3.46447 3.46447C4.92893 2 7.28595 2 12 2C16.714 2 19.0711 2 20.5355 3.46447C22 4.92893 22 7.28595 22 12C22 16.714 22 19.0711 20.5355 20.5355C19.0711 22 16.714 22 12 22Z"
        opacity=".75"
      />
      <Path d="M20.5355 3.46447C19.0711 2 16.714 2 12 2C7.28595 2 4.92893 2 3.46447 3.46447C2 4.92893 2 7.28595 2 12C2 16.714 2 19.0711 3.46447 20.5355" />
    </G>
  </Svg>
);
export const ChevronDown = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <Path
      fill="none"
      stroke={color}
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.9"
      d="M19 9L12 15L5 9"
    />
  </Svg>
);
export const ChevronUp = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <Path
      fill="none"
      stroke={color}
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.9"
      d="M5 15L12 9L19 15"
    />
  </Svg>
);
export const Minus = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <Path
      fill="none"
      stroke={color}
      strokeLinecap="round"
      strokeWidth="1.9"
      d="M5 12H19"
    />
  </Svg>
);
export const ChevronRight = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G
      fill="none"
      stroke={color}
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
    >
      <Path d="M9 5L15 12L9 19" opacity=".75" />
      <Path d="M12 8.5L15 12L9 19" />
    </G>
  </Svg>
);
export const ChevronLeft = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G
      fill="none"
      stroke={color}
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
    >
      <Path d="M15 5L9 12L15 19" opacity=".75" />
      <Path d="M12 8.5L9 12L15 19" />
    </G>
  </Svg>
);
export const Check = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M9 17L19 7" opacity=".75" />
      <Path d="M5 13L9 17" />
    </G>
  </Svg>
);
export const LogOut = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M9.00195 7C9.01406 4.82497 9.11051 3.64706 9.87889 2.87868C10.7576 2 12.1718 2 15.0002 2L16.0002 2C18.8286 2 20.2429 2 21.1215 2.87868C22.0002 3.75736 22.0002 5.17157 22.0002 8L22.0002 16C22.0002 18.8284 22.0002 20.2426 21.1215 21.1213C20.2429 22 18.8286 22 16.0002 22H15.0002C12.1718 22 10.7576 22 9.87889 21.1213C9.11051 20.3529 9.01406 19.175 9.00195 17"
        opacity=".75"
      />
      <Path strokeLinejoin="round" d="M15 12L2 12M5.5 15L2 12L5.5 9" />
    </G>
  </Svg>
);
export const ArrowDown = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G
      fill="none"
      stroke={color}
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
    >
      <Path d="M12 4V20" opacity=".75" />
      <Path d="M18 14L12 20L6 14" />
    </G>
  </Svg>
);
export const RotateCcw = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G
      fill="none"
      stroke={color}
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
    >
      <Path
        d="M18.3637 8.05025L17.6566 7.34315C14.5324 4.21895 9.4671 4.21895 6.3429 7.34315C3.21871 10.4673 3.21871 15.5327 6.3429 18.6569C9.4671 21.781 14.5324 21.781 17.6566 18.6569C19.4734 16.84 20.2337 14.3668 19.9374 12.0005"
        opacity=".75"
      />
      <Path d="M14.1211 8.04928H18.3637L18.3637 3.80664" />
    </G>
  </Svg>
);
export const Settings = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Circle cx="12" cy="12" r="3" />
      <Path
        d="M12.0005 2C12.9324 2 13.3983 2 13.7658 2.15224C14.2559 2.35523 14.6452 2.74458 14.8482 3.23463C14.9409 3.45833 14.9772 3.71848 14.9914 4.09794C15.0122 4.65566 15.2982 5.17191 15.7816 5.45096C16.2649 5.73002 16.855 5.71959 17.3484 5.4588C17.6841 5.28136 17.9276 5.18269 18.1676 5.15109C18.6935 5.08185 19.2254 5.22436 19.6462 5.54727C19.9618 5.78945 20.1948 6.19297 20.6607 7C21.1267 7.80703 21.3596 8.21055 21.4116 8.60497C21.4808 9.13087 21.3383 9.66273 21.0154 10.0835C20.868 10.2757 20.6608 10.4371 20.3392 10.6392C19.8667 10.9361 19.5626 11.4418 19.5626 11.9999C19.5626 12.558 19.8666 13.0639 20.3392 13.3608C20.6607 13.5628 20.8679 13.7243 21.0153 13.9164C21.3382 14.3372 21.4807 14.8691 21.4115 15.395C21.3595 15.7894 21.1266 16.1929 20.6606 16.9999C20.1947 17.807 19.9617 18.2105 19.6461 18.4527C19.2253 18.7756 18.6934 18.9181 18.1675 18.8488C17.9275 18.8172 17.6841 18.7186 17.3484 18.5412C16.8549 18.2804 16.2648 18.2699 15.7815 18.549C15.2982 18.8281 15.0122 19.3443 14.9914 19.902C14.9772 20.2815 14.9409 20.5417 14.8482 20.7654C14.6452 21.2554 14.2559 21.6448 13.7658 21.8478C13.3983 22 12.9324 22 12.0005 22C11.0686 22 10.6027 22 10.2351 21.8478C9.74505 21.6448 9.35571 21.2554 9.15272 20.7654C9.06006 20.5417 9.0238 20.2815 9.0096 19.9021C8.98874 19.3443 8.70273 18.8281 8.21939 18.549C7.73605 18.27 7.14596 18.2804 6.65253 18.5412C6.31681 18.7186 6.07338 18.8173 5.83333 18.8489C5.30743 18.9181 4.77557 18.7756 4.35475 18.4527C4.03913 18.2106 3.80616 17.807 3.34022 17C2.87428 16.193 2.64131 15.7894 2.58938 15.395C2.52015 14.8691 2.66266 14.3373 2.98557 13.9165C3.13297 13.7244 3.34013 13.5629 3.66167 13.3608C4.13424 13.0639 4.43832 12.5581 4.43835 12C4.43838 11.4419 4.13429 10.936 3.66167 10.639C3.34019 10.437 3.13305 10.2756 2.98566 10.0835C2.66276 9.66266 2.52025 9.1308 2.58948 8.60491C2.64141 8.21048 2.87438 7.80697 3.34032 6.99993C3.80626 6.1929 4.03923 5.78938 4.35485 5.5472C4.77567 5.22429 5.30753 5.08178 5.83342 5.15102C6.07349 5.18262 6.31693 5.2813 6.65268 5.45876C7.14608 5.71954 7.73612 5.72996 8.21943 5.45093C8.70274 5.17189 8.98875 4.65568 9.0096 4.09799C9.02379 3.7185 9.06005 3.45834 9.15272 3.23463C9.35571 2.74458 9.74505 2.35523 10.2351 2.15224C10.6027 2 11.0686 2 12.0005 2Z"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Code = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <Path
      d="M8 5l-7 7 7 7M16 5l7 7-7 7"
      stroke={color}
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth={1.7}
    />
  </Svg>
);
export const SlidersHorizontal = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M9.5 14C11.1569 14 12.5 15.3431 12.5 17C12.5 18.6568 11.1569 20 9.5 20C7.84315 20 6.5 18.6568 6.5 17C6.5 15.3431 7.84315 14 9.5 14Z" />
      <Path d="M14.5 3.99998C12.8431 3.99998 11.5 5.34312 11.5 6.99998C11.5 8.65683 12.8431 9.99998 14.5 9.99998C16.1569 9.99998 17.5 8.65683 17.5 6.99998C17.5 5.34312 16.1569 3.99998 14.5 3.99998Z" />
      <Path d="M13 17H22" opacity=".75" />
      <Path d="M11 7L2 6.9585" opacity=".75" />
      <Path d="M2 17H6" opacity=".75" />
      <Path d="M22 7H18" opacity=".75" />
    </G>
  </Svg>
);
export const Copy = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M12 22H15C17.8284 22 19.2426 22 20.1213 21.1213C21 20.2426 21 18.8284 21 16V11C21 8.17157 21 6.75736 20.1213 5.87868C19.2426 5 17.8284 5 15 5H12C9.17157 5 7.75736 5 6.87868 5.87868C6 6.75736 6 8.17157 6 11V16C6 18.8284 6 20.2426 6.87868 21.1213C7.75736 22 9.17157 22 12 22Z" />
      <Path
        d="M6 19C4.34315 19 3 17.6569 3 16V10C3 6.22876 3 4.34315 4.17157 3.17157C5.34315 2 7.22876 2 11 2H15C16.6569 2 18 3.34315 18 5"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Compose = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.75">
      <Path d="M22 10.5V12C22 16.714 22 19.0711 20.5355 20.5355C19.0711 22 16.714 22 12 22C7.28595 22 4.92893 22 3.46447 20.5355C2 19.0711 2 16.714 2 12C2 7.28595 2 4.92893 3.46447 3.46447C4.92893 2 7.28595 2 12 2H13.5" />
      <Path d="M16.652 3.45506L17.3009 2.80624C18.3759 1.73125 20.1188 1.73125 21.1938 2.80624C22.2687 3.88124 22.2687 5.62415 21.1938 6.69914L20.5449 7.34795M16.652 3.45506C16.652 3.45506 16.7331 4.83379 17.9497 6.05032C19.1662 7.26685 20.5449 7.34795 20.5449 7.34795M16.652 3.45506L10.6872 9.41993C10.2832 9.82394 10.0812 10.0259 9.90743 10.2487C9.70249 10.5114 9.52679 10.7957 9.38344 11.0965C9.26191 11.3515 9.17157 11.6225 8.99089 12.1646L8.41242 13.9M8.41242 13.9L8.03811 15.0229C7.9492 15.2897 8.01862 15.5837 8.21744 15.7826C8.41626 15.9814 8.71035 16.0508 8.97709 15.9619L10.1 15.5876L11.8354 15.0091C12.3775 14.8284 12.6485 14.7381 12.9035 14.6166C13.2043 14.4732 13.4886 14.2975 13.7513 14.0926C13.9741 13.9188 14.1761 13.7168 14.5801 13.3128L20.5449 7.34795M10.1 15.5876L8.41242 13.9" />
    </G>
  </Svg>
);
export const MoreHorizontal = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Circle cx="5" cy="12" r="2" />
      <Circle cx="12" cy="12" r="2" opacity=".75" />
      <Circle cx="19" cy="12" r="2" />
    </G>
  </Svg>
);
export const Paperclip = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M7.9175 17.8068L15.8084 10.2535C16.7558 9.34668 16.7558 7.87637 15.8084 6.96951M3 10.0346L9.40419 3.90441C12.0569 1.3652 16.3578 1.3652 19.0105 3.90441" />
      <Path
        d="M15.8079 6.9694C14.8605 6.06254 13.3245 6.06253 12.3771 6.9694L4.5434 14.4679C2.74335 16.191 2.74335 18.9846 4.5434 20.7076C6.34344 22.4306 9.2619 22.4306 11.0619 20.7076L19.01 13.0996C21.6627 10.5604 21.6627 6.44351 19.01 3.9043"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Star = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M6.67589 7.62805L6.03954 7.77203C3.57986 8.32856 2.35002 8.60682 2.05742 9.54773C1.76482 10.4886 2.60325 11.4691 4.2801 13.4299L4.71392 13.9372C5.19043 14.4944 5.42868 14.773 5.53586 15.1177C5.64305 15.4624 5.60703 15.8341 5.53498 16.5776L5.4694 17.2544C5.21588 19.8706 5.08912 21.1787 5.85515 21.7602C6.62118 22.3417 7.77268 21.8115 10.0757 20.7512L10.6715 20.4768C11.3259 20.1755 11.6531 20.0248 12 20.0248C12.3469 20.0248 12.6741 20.1755 13.3285 20.4768L13.9243 20.7512C16.2273 21.8115 17.3788 22.3417 18.1449 21.7602C18.9109 21.1787 18.7841 19.8706 18.5306 17.2544L18.465 16.5776C18.393 15.8341 18.357 15.4624 18.4641 15.1177C18.5713 14.773 18.8096 14.4944 19.2861 13.9372L19.7199 13.4299C21.3968 11.4691 22.2352 10.4886 21.9426 9.54773C21.65 8.60682 20.4201 8.32856 17.9605 7.77203L17.3241 7.62805C16.6251 7.4699 16.2757 7.39083 15.9951 7.17781C15.7144 6.96479 15.5345 6.64193 15.1745 5.99623L14.8468 5.40837C13.5802 3.13612 12.9469 2 12 2C11.0531 2 10.4198 3.13613 9.15316 5.40838L8.82547 5.99623C8.46553 6.64194 8.28555 6.96479 8.00494 7.17781C7.72433 7.39083 7.37485 7.4699 6.67589 7.62805Z"
        opacity=".75"
      />
      <Path d="M18.4834 16.7674L18.5306 17.2544C18.7841 19.8706 18.9109 21.1787 18.1449 21.7602C17.3788 22.3417 16.2273 21.8116 13.9243 20.7512L13.3285 20.4768C12.6741 20.1755 12.3469 20.0249 12 20.0249C11.6531 20.0249 11.3259 20.1755 10.6715 20.4768L10.0757 20.7512C7.77267 21.8116 6.62117 22.3417 5.85515 21.7602C5.08912 21.1787 5.21588 19.8706 5.4694 17.2544L5.53498 16.5776C5.60703 15.8341 5.64305 15.4624 5.53586 15.1177C5.42868 14.7731 5.19042 14.4944 4.71392 13.9372L4.71392 13.9372L4.2801 13.4299C2.60325 11.4691 1.76482 10.4887 2.05742 9.54774C2.35002 8.60682 3.57986 8.32856 6.03954 7.77204L6.67589 7.62806C7.37485 7.46991 7.72433 7.39083 8.00494 7.17781C8.04432 7.14792 8.08172 7.11586 8.11791 7.08105" />
    </G>
  </Svg>
);
export const PanelRight = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G
      transform="translate(24 0) scale(-1 1)"
      stroke={color}
      strokeWidth="1.75"
      strokeLinecap="round"
    >
      <Rect x="3" y="4.5" width="18" height="15" rx="3" />
      <Path d="M9 5v14" />
      <Path d="M5.5 9h1m-1 3h1" opacity=".8" />
    </G>
  </Svg>
);
export function Globe({ size, color }: Props) {
  return (
    <Svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke={color}
      strokeWidth={1.5}
    >
      <Circle cx="12" cy="12" r="10" />
      <Ellipse cx="12" cy="12" rx="4" ry="10" />
      <Path d="M2 12h20" />
    </Svg>
  );
}
export const Codex = ({ size, color }: Props) => (
  <Svg width={size} height={size} viewBox="0 0 24 24">
    <Path
      fillRule="evenodd"
      fill={color}
      d="M9.205 8.658v-2.26c0-.19.072-.333.238-.428l4.543-2.616c.619-.357 1.356-.523 2.117-.523 2.854 0 4.662 2.212 4.662 4.566 0 .167 0 .357-.024.547l-4.71-2.759a.797.797 0 00-.856 0l-5.97 3.473zm10.609 8.8V12.06c0-.333-.143-.57-.429-.737l-5.97-3.473 1.95-1.118a.433.433 0 01.476 0l4.543 2.617c1.309.76 2.189 2.378 2.189 3.948 0 1.808-1.07 3.473-2.76 4.163zM7.802 12.703l-1.95-1.142c-.167-.095-.239-.238-.239-.428V5.899c0-2.545 1.95-4.472 4.591-4.472 1 0 1.927.333 2.712.928L8.23 5.067c-.285.166-.428.404-.428.737v6.898zM12 15.128l-2.795-1.57v-3.33L12 8.658l2.795 1.57v3.33L12 15.128zm1.796 7.23c-1 0-1.927-.332-2.712-.927l4.686-2.712c.285-.166.428-.404.428-.737v-6.898l1.974 1.142c.167.095.238.238.238.428v5.233c0 2.545-1.974 4.472-4.614 4.472zm-5.637-5.303l-4.544-2.617c-1.308-.761-2.188-2.378-2.188-3.948A4.482 4.482 0 014.21 6.327v5.423c0 .333.143.571.428.738l5.947 3.449-1.95 1.118a.432.432 0 01-.476 0zm-.262 3.9c-2.688 0-4.662-2.021-4.662-4.519 0-.19.024-.38.047-.57l4.686 2.71c.286.167.571.167.856 0l5.97-3.448v2.26c0 .19-.07.333-.237.428l-4.543 2.616c-.619.357-1.356.523-2.117.523zm5.899 2.83a5.947 5.947 0 005.827-4.756C22.287 18.339 24 15.84 24 13.296c0-1.665-.713-3.282-1.998-4.448.119-.5.19-.999.19-1.498 0-3.401-2.759-5.947-5.946-5.947-.642 0-1.26.095-1.88.31A5.962 5.962 0 0010.205 0a5.947 5.947 0 00-5.827 4.757C1.713 5.447 0 7.945 0 10.49c0 1.666.713 3.283 1.998 4.448-.119.5-.19 1-.19 1.499 0 3.401 2.759 5.946 5.946 5.946.642 0 1.26-.095 1.88-.309a5.96 5.96 0 004.162 1.713z"
    />
  </Svg>
);
export const Claude = ({ size, color }: Props) => (
  <Svg width={size} height={size} viewBox="0 0 24 24">
    <Path
      fillRule="evenodd"
      fill="#d97757"
      d="M4.709 15.955l4.72-2.647.08-.23-.08-.128H9.2l-.79-.048-2.698-.073-2.339-.097-2.266-.122-.571-.121L0 11.784l.055-.352.48-.321.686.06 1.52.103 2.278.158 1.652.097 2.449.255h.389l.055-.157-.134-.098-.103-.097-2.358-1.596-2.552-1.688-1.336-.972-.724-.491-.364-.462-.158-1.008.656-.722.881.06.225.061.893.686 1.908 1.476 2.491 1.833.365.304.145-.103.019-.073-.164-.274-1.355-2.446-1.446-2.49-.644-1.032-.17-.619a2.97 2.97 0 01-.104-.729L6.283.134 6.696 0l.996.134.42.364.62 1.414 1.002 2.229 1.555 3.03.456.898.243.832.091.255h.158V9.01l.128-1.706.237-2.095.23-2.695.08-.76.376-.91.747-.492.584.28.48.685-.067.444-.286 1.851-.559 2.903-.364 1.942h.212l.243-.242.985-1.306 1.652-2.064.73-.82.85-.904.547-.431h1.033l.76 1.129-.34 1.166-1.064 1.347-.881 1.142-1.264 1.7-.79 1.36.073.11.188-.02 2.856-.606 1.543-.28 1.841-.315.833.388.091.395-.328.807-1.969.486-2.309.462-3.439.813-.042.03.049.061 1.549.146.662.036h1.622l3.02.225.79.522.474.638-.079.485-1.215.62-1.64-.389-3.829-.91-1.312-.329h-.182v.11l1.093 1.068 2.006 1.81 2.509 2.33.127.578-.322.455-.34-.049-2.205-1.657-.851-.747-1.926-1.62h-.128v.17l.444.649 2.345 3.521.122 1.08-.17.353-.608.213-.668-.122-1.374-1.925-1.415-2.167-1.143-1.943-.14.08-.674 7.254-.316.37-.729.28-.607-.461-.322-.747.322-1.476.389-1.924.315-1.53.286-1.9.17-.632-.012-.042-.14.018-1.434 1.967-2.18 2.945-1.726 1.845-.414.164-.717-.37.067-.662.401-.589 2.388-3.036 1.44-1.882.93-1.086-.006-.158h-.055L4.132 18.56l-1.13.146-.487-.456.061-.746.231-.243 1.908-1.312-.006.006z"
    />
  </Svg>
);
export const CommandStep = ({ size, color }: Props) => (
  <Svg width={size} height={size} viewBox="0 0 24 24" fill="none">
    <Path
      d="M7 8l-5 4 5 4m10-8 5 4-5 4M14 4l-4 16"
      stroke={color}
      strokeWidth={1.6}
      strokeLinecap="round"
      strokeLinejoin="round"
    />
  </Svg>
);
export const Loader = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G
      fill="none"
      stroke={color}
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
    >
      <Path d="M20.3069 6.42907C19.9512 5.89986 19.5393 5.39713 19.0714 4.92923C18.6035 4.46134 18.1008 4.0495 17.5716 3.69373M21.8132 13.9343C21.9359 13.3085 22.0002 12.6618 22.0002 12.0001C22.0002 11.3384 21.9359 10.6917 21.8132 10.066M17.5711 20.3068C18.1003 19.9511 18.6031 19.5392 19.071 19.0713C19.5389 18.6034 19.9507 18.1007 20.3065 17.5715M10.0659 21.8131C10.6917 21.9358 11.3384 22 12.0001 22C12.6618 22 13.3085 21.9358 13.9342 21.8131M3.69336 17.571C4.04914 18.1002 4.46097 18.6029 4.92887 19.0708C5.39676 19.5387 5.89949 19.9506 6.4287 20.3064" />
      <Path
        d="M2.18691 10.0657C2.06427 10.6915 2 11.3382 2 11.9999C2 12.6616 2.06427 13.3083 2.18691 13.9341M6.42903 3.69321C5.89982 4.04898 5.39709 4.46082 4.92919 4.92872C4.4613 5.39661 4.04946 5.89934 3.69369 6.42855M13.9343 2.18691C13.3085 2.06427 12.6618 2 12.0001 2C11.3384 2 10.6917 2.06427 10.0659 2.18691"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const MessageSquare = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <Path
      fill="none"
      stroke={color}
      strokeLinecap="round"
      strokeWidth="1.75"
      d="M22 12C22 17.5228 17.5228 22 12 22C10.4003 22 8.88837 21.6244 7.54753 20.9565C7.19121 20.7791 6.78393 20.72 6.39939 20.8229L4.17335 21.4185C3.20701 21.677 2.32295 20.793 2.58151 19.8267L3.17712 17.6006C3.28001 17.2161 3.22094 16.8088 3.04346 16.4525C2.37562 15.1116 2 13.5997 2 12C2 6.47715 6.47715 2 12 2C17.5228 2 22 6.47715 22 12Z"
    />
  </Svg>
);
export const Edit = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M14.3601 4.07866L15.2869 3.15178C16.8226 1.61607 19.3125 1.61607 20.8482 3.15178C22.3839 4.68748 22.3839 7.17735 20.8482 8.71306L19.9213 9.63993L11.4001 18.1612L11.4001 18.1612C10.8229 18.7383 10.5344 19.0269 10.2162 19.2751C9.84082 19.5679 9.43469 19.8189 9.00498 20.0237C8.6407 20.1973 8.25353 20.3263 7.47919 20.5844L7.47918 20.5844L4.19792 21.6782L3.39584 21.9456C3.01478 22.0726 2.59466 21.9734 2.31063 21.6894C2.0266 21.4053 1.92743 20.9852 2.05445 20.6042L2.32181 19.8021L3.41556 16.5208C3.67368 15.7465 3.80273 15.3593 3.97634 14.995C4.18114 14.5653 4.43213 14.1592 4.7249 13.7838C4.97308 13.4656 5.26166 13.1771 5.83881 12.5999L5.83882 12.5999L14.3601 4.07866Z" />
      <Path
        d="M14.3605 4.07861C14.3605 4.07861 14.4764 6.04823 16.2143 7.78613C17.9522 9.52403 19.9218 9.63989 19.9218 9.63989M4.19838 21.6781L2.32227 19.802"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Eye = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M12 4C7.81811 4 4.97196 6.49956 3.27489 8.70433C2.42496 9.80853 2 10.3606 2 12C2 13.6394 2.42496 14.1915 3.27489 15.2957C4.97196 17.5004 7.81811 20 12 20C16.1819 20 19.028 17.5004 20.7251 15.2957C21.575 14.1915 22 13.6394 22 12C22 10.3606 21.575 9.80853 20.7251 8.70433C19.028 6.49956 16.1819 4 12 4Z"
        opacity=".75"
      />
      <Path d="M15 12C15 13.6569 13.6569 15 12 15C10.3431 15 9 13.6569 9 12C9 10.3431 10.3431 9 12 9C13.6569 9 15 10.3431 15 12Z" />
    </G>
  </Svg>
);
export const EyeOff = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M2 7C2 7 5 14 12 14C13.34 14 14.5334 13.7435 15.5872 13.3287C16.9547 12.7904 18.0872 11.9856 19 11.1288C21.0586 9.19661 22 7 22 7" />
      <Path
        d="M12 14.0001V16.5001M15.5872 13.3288L17 15.5001M8.41281 13.3288L7 15.5001M19 11.1289L20.5 12.6289M5 11.1289L3.5 12.6289"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const GitFork = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M12 22C7.28595 22 4.92893 22 3.46447 20.5355C2 19.0711 2 16.714 2 12C2 7.28595 2 4.92893 3.46447 3.46447C4.92893 2 7.28595 2 12 2C16.714 2 19.0711 2 20.5355 3.46447C22 4.92893 22 7.28595 22 12C22 16.714 22 19.0711 20.5355 20.5355C19.0711 22 16.714 22 12 22Z"
        opacity=".75"
      />
      <Path d="M12 6.5V12.5C12 14.7091 13.7909 16.5 16 16.5" />
      <Path strokeLinejoin="round" d="M16 16.5H18M16.5 18L18 16.5L16.5 15" />
      <G opacity=".75">
        <Path d="M8 16.5C10.2091 16.5 12 14.7091 12 12.5V6.5" />
        <Path strokeLinejoin="round" d="M8 16.5H6M7.5 18L6 16.5L7.5 15" />
      </G>
    </G>
  </Svg>
);
export const Trash = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M20.5001 6H3.5" />
      <Path d="M18.8332 8.5L18.3732 15.3991C18.1962 18.054 18.1077 19.3815 17.2427 20.1907C16.3777 21 15.0473 21 12.3865 21H11.6132C8.95235 21 7.62195 21 6.75694 20.1907C5.89194 19.3815 5.80344 18.054 5.62644 15.3991L5.1665 8.5" />
      <Path d="M9.5 11L10 16" opacity=".75" />
      <Path d="M14.5 11L14 16" opacity=".75" />
      <Path
        d="M6.5 6C6.55588 6 6.58382 6 6.60915 5.99936C7.43259 5.97849 8.15902 5.45491 8.43922 4.68032C8.44784 4.65649 8.45667 4.62999 8.47434 4.57697L8.57143 4.28571L8.57143 4.2857C8.65431 4.03708 8.69575 3.91275 8.75071 3.8072C8.97001 3.38607 9.37574 3.09364 9.84461 3.01877C9.96213 3 10.0932 3 10.3553 3H13.6447C13.9068 3 14.0379 3 14.1554 3.01877C14.6243 3.09364 15.03 3.38607 15.2493 3.8072C15.3043 3.91276 15.3457 4.03708 15.4286 4.28571L15.5257 4.57697L15.5258 4.57733C15.5433 4.63004 15.5522 4.65656 15.5608 4.68032C15.841 5.45491 16.5674 5.97849 17.3909 5.99936C17.4162 6 17.4441 6 17.5 6"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Download = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M17 9.00195C19.175 9.01406 20.3529 9.11051 21.1213 9.8789C22 10.7576 22 12.1718 22 15.0002V16.0002C22 18.8286 22 20.2429 21.1213 21.1215C20.2426 22.0002 18.8284 22.0002 16 22.0002H16H8C5.17157 22.0002 3.75736 22.0002 2.87868 21.1215C2 20.2429 2 18.8286 2 16.0002V15.0002C2 12.1718 2 10.7576 2.87868 9.87889C3.64706 9.11051 4.82497 9.01406 7 9.00195"
        opacity=".75"
      />
      <Path strokeLinejoin="round" d="M12 2L12 15M15 11.5L12 15L9 11.5" />
    </G>
  </Svg>
);
export const AlertTriangle = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M11.6363 21H12.3637C17.7864 21 20.4978 21 21.5937 19.428C22.6897 17.856 21.4771 15.7061 19.0519 11.4063L18.6883 10.7615C15.7699 5.58716 14.3107 3 12 3C9.68925 3 8.23007 5.58716 5.31171 10.7615L4.94805 11.4063C2.52291 15.7061 1.31034 17.856 2.40626 19.428C3.50217 21 6.21356 21 11.6363 21Z"
        opacity=".75"
      />
      <Path d="M12 8V13" />
      <Path strokeLinejoin="round" d="M12 16H12.0001" />
    </G>
  </Svg>
);
export const AlertCircle = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Circle cx="12" cy="12" r="10" opacity=".75" />
      <Path d="M12 7V13" />
      <Path strokeLinejoin="round" d="M12 16H12.0001" />
    </G>
  </Svg>
);
export const Clock = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Circle cx="12" cy="12" r="10" opacity=".75" />
      <Path strokeLinejoin="round" d="M12 8V12L14.5 14.5" />
    </G>
  </Svg>
);
export const InstallPackage = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M17.5777 4.43152L15.5777 3.38197C13.8221 2.46066 12.9443 2 12 2C11.0557 2 10.1779 2.46066 8.42229 3.38197L6.42229 4.43152C4.27063 5.56066 3.19479 6.12523 2.5974 7.13974C2 8.15425 2 9.41667 2 11.9415V12.0585C2 14.5833 2 15.8458 2.5974 16.8603C3.19479 17.8748 4.27063 18.4393 6.42229 19.5685L8.42229 20.618C10.1779 21.5393 11.0557 22 12 22C12.9443 22 13.8221 21.5393 15.5777 20.618L17.5777 19.5685C19.7294 18.4393 20.8052 17.8748 21.4026 16.8603C22 15.8458 22 14.5833 22 12.0585V11.9415C22 9.41667 22 8.15425 21.4026 7.13974C20.8052 6.12523 19.7294 5.56066 17.5777 4.43152Z" />
      <Path d="M21 7.5L12 12M12 12L3 7.5M12 12V21.5" opacity=".75" />
    </G>
  </Svg>
);
export const Monitor = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M8 17H16C18.8284 17 20.2426 17 21.1213 16.1213C22 15.2426 22 13.8284 22 11V10C22 6.22876 22 4.34315 20.8284 3.17157C19.6569 2 17.7712 2 14 2H10C6.22876 2 4.34315 2 3.17157 3.17157C2 4.34315 2 6.22876 2 10V11C2 13.8284 2 15.2426 2.87868 16.1213C3.75736 17 5.17157 17 8 17Z" />
      <Path d="M16 22H12M12 22H8M12 22V17" opacity=".75" />
      <Path d="M22 13H2" opacity=".75" />
    </G>
  </Svg>
);
export const Bell = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M18.7491 9.70957V9.00496C18.7491 5.13623 15.7274 2 12 2C8.27256 2 5.25087 5.13623 5.25087 9.00496V9.70957C5.25087 10.5552 5.00972 11.3818 4.5578 12.0854L3.45036 13.8095C2.43882 15.3843 3.21105 17.5249 4.97036 18.0229C9.57274 19.3257 14.4273 19.3257 19.0296 18.0229C20.789 17.5249 21.5612 15.3843 20.5496 13.8095L19.4422 12.0854C18.9903 11.3818 18.7491 10.5552 18.7491 9.70957Z" />
      <Path
        d="M7.5 19C8.15503 20.7478 9.92246 22 12 22C14.0775 22 15.845 20.7478 16.5 19"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Activity = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M5 15H6.39445C7.1804 15 7.57337 15 7.90501 15.1775C8.23665 15.355 8.45463 15.682 8.8906 16.3359L9.05039 16.5756C9.47306 17.2096 9.68439 17.5266 9.97087 17.5096C10.2573 17.4926 10.4297 17.1528 10.7743 16.4732L12.7404 12.5965C13.0987 11.8899 13.2779 11.5366 13.5711 11.5248C13.8642 11.5131 14.0711 11.8509 14.485 12.5265L15.1222 13.567C15.5512 14.2672 15.7656 14.6174 16.1072 14.8087C16.4487 15 16.8593 15 17.6805 15H19" />
      <Path
        d="M12 22C7.28595 22 4.92893 22 3.46447 20.5355C2 19.0711 2 16.714 2 12C2 7.28595 2 4.92893 3.46447 3.46447C4.92893 2 7.28595 2 12 2C16.714 2 19.0711 2 20.5355 3.46447C22 4.92893 22 7.28595 22 12C22 16.714 22 19.0711 20.5355 20.5355C19.0711 22 16.714 22 12 22Z"
        opacity=".75"
      />
    </G>
  </Svg>
);

export const Bot = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round">
      <Path
        strokeWidth="1.5"
        d="M19.9458 12.5732C20.5207 12.6331 20.9393 12.7418 21.268 12.9391C22.0003 13.3784 22.0003 14.0855 22.0003 15.4997C22.0003 16.9139 22.0003 17.621 21.268 18.0604C20.9393 18.2576 20.5207 18.3663 19.9458 18.4262"
      />
      <Path
        strokeWidth="1.5"
        d="M4.05448 18.4262C3.47962 18.3663 3.06096 18.2576 2.73223 18.0604C2 17.621 2 16.9139 2 15.4997C2 14.0855 2 13.3784 2.73223 12.9391C3.06096 12.7418 3.47962 12.6331 4.05448 12.5732"
      />
      <Path
        strokeWidth="1.5"
        d="M10.4 22H13.6C16.617 22 18.1255 22 19.0627 21.0481C19.6369 20.4649 19.8594 19.664 19.9455 18.4265C20 17.644 20 16.6869 20 15.5C20 14.3131 20 13.356 19.9455 12.5735C19.8594 11.336 19.6369 10.5351 19.0627 9.9519C18.1255 9 16.617 9 13.6 9H10.4C7.38301 9 5.87452 9 4.93726 9.9519C4.36306 10.5351 4.14064 11.336 4.05448 12.5735C4 13.356 4 14.3131 4 15.5C4 16.6869 4 17.644 4.05448 18.4265C4.14064 19.664 4.36306 20.4649 4.93726 21.0481C5.87452 22 7.38301 22 10.4 22Z"
      />
      <Circle cx="12" cy="3.5" r="1.5" strokeWidth="1.5" />
      <Path strokeWidth="1.5" d="M12 5V9" opacity=".75" />
      <Path
        strokeWidth="1.5"
        d="M9 18C9.85038 18.6303 10.8846 19 12 19C13.1154 19 14.1496 18.6303 15 18"
        opacity=".75"
      />
      <Path
        d="M15.5 13.5C15.5 14.0523 15.2761 14.5 15 14.5C14.7239 14.5 14.5 14.0523 14.5 13.5C14.5 12.9477 14.7239 12.5 15 12.5C15.2761 12.5 15.5 12.9477 15.5 13.5Z"
        opacity=".75"
      />
      <Ellipse cx="9" cy="13.5" opacity=".75" rx=".5" ry="1" />
    </G>
  </Svg>
);

export const Info = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Circle cx="12" cy="12" r="10" opacity=".75" />
      <Path d="M12 17V11" />
      <Path strokeLinejoin="round" d="M12 8H12.0001" />
    </G>
  </Svg>
);

export const Mail = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M10 20H14C17.7712 20 19.6569 20 20.8284 18.8284C22 17.6569 22 15.7712 22 12C22 8.22876 22 6.34315 20.8284 5.17157C19.6569 4 17.7712 4 14 4H10C6.22876 4 4.34315 4 3.17157 5.17157C2 6.34315 2 8.22876 2 12C2 15.7712 2 17.6569 3.17157 18.8284C4.34315 20 6.22876 20 10 20Z"
        opacity=".75"
      />
      <Path d="M6 8L8.1589 9.79908C9.99553 11.3296 10.9139 12.0949 12 12.0949C13.0861 12.0949 14.0045 11.3296 15.8411 9.79908L18 8" />
    </G>
  </Svg>
);

export const Server = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M6 21H18C19.8856 21 20.8284 21 21.4142 20.4142C22 19.8284 22 18.8856 22 17C22 15.1144 22 14.1716 21.4142 13.5858C20.8284 13 19.8856 13 18 13H6C4.11438 13 3.17157 13 2.58579 13.5858C2 14.1716 2 15.1144 2 17C2 18.8856 2 19.8284 2.58579 20.4142C3.17157 21 4.11438 21 6 21Z"
        opacity=".75"
      />
      <Path
        d="M6 10H18C19.8856 10 20.8284 10 21.4142 9.41421C22 8.82843 22 7.88562 22 6C22 4.11438 22 3.17157 21.4142 2.58579C20.8284 2 19.8856 2 18 2H6C4.11438 2 3.17157 2 2.58579 2.58579C2 3.17157 2 4.11438 2 6C2 7.88562 2 8.82843 2.58579 9.41421C3.17157 10 4.11438 10 6 10Z"
        opacity=".75"
      />
      <Path d="M11 6H18" />
      <Path d="M6 6H8" />
      <Path d="M11 17H18" />
      <Path d="M6 17H8" />
    </G>
  </Svg>
);

export const Users = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Circle cx="9" cy="6" r="4" />
      <Path
        d="M12.584 4.22144C13.1302 3.48059 14.0091 3 15.0002 3C16.657 3 18.0002 4.34315 18.0002 6C18.0002 7.65685 16.657 9 15.0002 9C14.0091 9 13.1302 8.51941 12.584 7.77856"
        opacity=".75"
      />
      <Ellipse cx="9" cy="17" rx="7" ry="4" />
      <Path
        d="M18 14C19.7542 14.3847 21 15.3589 21 16.5C21 17.5293 19.9863 18.4229 18.5 18.8704"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Upload = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M17 9.00195C19.175 9.01406 20.3529 9.11051 21.1213 9.8789C22 10.7576 22 12.1718 22 15.0002V16.0002C22 18.8286 22 20.2429 21.1213 21.1215C20.2426 22.0002 18.8284 22.0002 16 22.0002H16H8C5.17157 22.0002 3.75736 22.0002 2.87868 21.1215C2 20.2429 2 18.8286 2 16.0002V15.0002C2 12.1718 2 10.7576 2.87868 9.87889C3.64706 9.11051 4.82497 9.01406 7 9.00195"
        opacity=".75"
      />
      <Path strokeLinejoin="round" d="M12 15L12 2M9 5.5L12 2L15 5.5" />
    </G>
  </Svg>
);
export const Archive = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M10.5 13.5H13.5C13.9659 13.5 14.1989 13.5 14.3827 13.4239C14.6277 13.3224 14.8224 13.1277 14.9239 12.8827C15 12.6989 15 12.4659 15 12C15 11.5341 15 11.3011 14.9239 11.1173C14.8224 10.8723 14.6277 10.6776 14.3827 10.5761C14.1989 10.5 13.9659 10.5 13.5 10.5H10.5C10.0341 10.5 9.80109 10.5 9.61732 10.5761C9.37229 10.6776 9.17761 10.8723 9.07612 11.1173C9 11.3011 9 11.5341 9 12C9 12.4659 9 12.6989 9.07612 12.8827C9.17761 13.1277 9.37229 13.3224 9.61732 13.4239C9.80109 13.5 10.0341 13.5 10.5 13.5Z" />
      <Path
        d="M20.5 7V13C20.5 16.7712 20.5 18.6569 19.3284 19.8284C18.1569 21 16.2712 21 12.5 21H11.5C7.72876 21 5.84315 21 4.67157 19.8284C3.5 18.6569 3.5 16.7712 3.5 13V7"
        opacity=".75"
      />
      <Path d="M4 7H20C20.9428 7 21.4142 7 21.7071 6.70711C22 6.41421 22 5.94281 22 5C22 4.05719 22 3.58579 21.7071 3.29289C21.4142 3 20.9428 3 20 3H4C3.05719 3 2.58579 3 2.29289 3.29289C2 3.58579 2 4.05719 2 5C2 5.94281 2 6.41421 2.29289 6.70711C2.58579 7 3.05719 7 4 7Z" />
    </G>
  </Svg>
);
export const FileText = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M3 10C3 6.22876 3 4.34315 4.17157 3.17157C5.34315 2 7.22876 2 11 2H13C16.7712 2 18.6569 2 19.8284 3.17157C21 4.34315 21 6.22876 21 10V14C21 17.7712 21 19.6569 19.8284 20.8284C18.6569 22 16.7712 22 13 22H11C7.22876 22 5.34315 22 4.17157 20.8284C3 19.6569 3 17.7712 3 14V10Z"
        opacity=".75"
      />
      <Path d="M8 12H16" />
      <Path d="M8 8H16" />
      <Path d="M8 16H13" />
    </G>
  </Svg>
);
export const Terminal = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M15.5 9L15.6716 9.17157C17.0049 10.5049 17.6716 11.1716 17.6716 12C17.6716 12.8284 17.0049 13.4951 15.6716 14.8284L15.5 15" />
      <Path d="M13.2939 7.17038L11.9998 12L10.7058 16.8296" />
      <Path d="M8.4997 9L8.32813 9.17157C6.99479 10.5049 6.32812 11.1716 6.32812 12C6.32812 12.8284 6.99479 13.4951 8.32813 14.8284L8.4997 15" />
      <Path
        d="M12 22C7.28595 22 4.92893 22 3.46447 20.5355C2 19.0711 2 16.714 2 12C2 7.28595 2 4.92893 3.46447 3.46447C4.92893 2 7.28595 2 12 2C16.714 2 19.0711 2 20.5355 3.46447C22 4.92893 22 7.28595 22 12C22 16.714 22 19.0711 20.5355 20.5355C19.0711 22 16.714 22 12 22Z"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const File = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M13 2.2627V5.0003C13 7.35732 13 8.53583 13.7322 9.26806C14.4645 10.0003 15.643 10.0003 18 10.0003H21.58"
        opacity=".75"
      />
      <Path
        strokeLinejoin="round"
        d="M3.17139 3.17157C4.34296 2 6.23851 2 10.0296 2C11.5546 2 12.3173 2.00011 13.0093 2.26562C13.7012 2.53114 14.2651 3.03857 15.3929 4.05365L19.3516 7.61621C20.6558 8.78998 21.3078 9.3774 21.6538 10.1543C21.9998 10.9312 22 11.8079 22 13.5625V14C22 17.7712 22 19.6566 20.8284 20.8281C19.6569 21.9997 17.7712 22 14 22L9.9969 21.9997C6.22761 21.9997 4.34284 21.9997 3.17157 20.8284C2 19.6569 2 17.7712 2 14V9.9982C2 6.22817 2 4.34296 3.17139 3.17157Z"
      />
    </G>
  </Svg>
);
export const Play = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M3 5.0329L3 18.9671C3 21.2763 5.53435 22.736 7.59662 21.6145L20.4086 14.6474C22.5305 13.4935 22.5305 10.5065 20.4086 9.35258L7.59661 2.38548C5.53435 1.26402 3 2.72368 3 5.0329Z"
        opacity=".75"
      />
      <Path d="M22 12C22 10.9648 21.4695 9.92953 20.4086 9.35258L7.59661 2.38548C5.53435 1.26402 3 2.72368 3 5.0329V12" />
    </G>
  </Svg>
);
export const ExternalLink = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path strokeLinejoin="round" d="M21 3L12 12M12 6.65625V12H17.3438" />
      <Path
        d="M22 12C22 16.714 22 19.0711 20.5355 20.5355C19.0711 22 16.714 22 12 22C7.28595 22 4.92893 22 3.46447 20.5355C2 19.0711 2 16.714 2 12C2 7.28595 2 4.92893 3.46447 3.46447C4.92893 2 7.28595 2 12 2"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Key = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        strokeLinejoin="round"
        d="M22 8.29344C22 11.7692 19.1708 14.5869 15.6807 14.5869C15.0439 14.5869 13.5939 14.4405 12.8885 13.8551L12.0067 14.7333C11.272 15.465 11.8598 15.465 12.1537 16.0505C12.1537 16.0505 12.8885 17.075 12.1537 18.0995C11.7128 18.6849 10.4783 19.5045 9.06754 18.0995L8.77362 18.3922C8.77362 18.3922 9.65538 19.4167 8.92058 20.4412C8.4797 21.0267 7.30403 21.6121 6.27531 20.5876L5.2466 21.6121C4.54119 22.3146 3.67905 21.9048 3.33616 21.6121L2.45441 20.7339C1.63143 19.9143 2.1115 19.0264 2.45441 18.6849L10.0963 11.0743C10.0963 11.0743 9.3615 9.90338 9.3615 8.29344C9.3615 4.81767 12.1907 2 15.6807 2C19.1708 2 22 4.81767 22 8.29344Z"
      />
      <Path
        d="M17.8853 8.29353C17.8853 9.50601 16.8984 10.4889 15.681 10.4889C14.4635 10.4889 13.4766 9.50601 13.4766 8.29353C13.4766 7.08105 14.4635 6.09814 15.681 6.09814C16.8984 6.09814 17.8853 7.08105 17.8853 8.29353Z"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Lock = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M8 22H16C18.8284 22 20.2426 22 21.1213 21.1213C22 20.2426 22 18.8284 22 16C22 13.1716 22 11.7574 21.1213 10.8787C20.2426 10 18.8284 10 16 10H8C5.17157 10 3.75736 10 2.87868 10.8787C2 11.7574 2 13.1716 2 16C2 18.8284 2 20.2426 2.87868 21.1213C3.75736 22 5.17157 22 8 22Z" />
      <Circle cx="12" cy="16" r="2" opacity=".75" />
      <Path
        d="M6 10V8C6 4.68629 8.68629 2 12 2C15.3137 2 18 4.68629 18 8V10"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Moon = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G
      fill="none"
      stroke={color}
      strokeLinecap="round"
      strokeLinejoin="round"
      strokeWidth="1.5"
    >
      <Path
        d="M12 22C17.5228 22 22 17.5228 22 12C22 11.5373 21.3065 11.4608 21.0672 11.8568C19.9289 13.7406 17.8615 15 15.5 15C11.9101 15 9 12.0899 9 8.5C9 6.13845 10.2594 4.07105 12.1432 2.93276C12.5392 2.69347 12.4627 2 12 2C6.47715 2 2 6.47715 2 12C2 17.5228 6.47715 22 12 22Z"
        opacity=".75"
      />
      <Path d="M8.67887 21.4353C4.78852 20.0659 2 16.3586 2 12C2 6.47715 6.47715 2 12 2C12.4627 2 12.5392 2.69347 12.1432 2.93276C10.2594 4.07105 9 6.13845 9 8.5C9 9.86422 9.42027 11.1303 10.1384 12.1758" />
    </G>
  </Svg>
);
export const Sun = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Circle cx="12" cy="12" r="6" />
      <Path d="M12 2V3" />
      <Path d="M12 21V22" />
      <Path d="M22 12L21 12" />
      <Path d="M3 12L2 12" />
      <Path d="M19.0703 4.9292L18.6775 5.32204" opacity=".75" />
      <Path d="M5.32227 18.6782L4.92943 19.0711" opacity=".75" />
      <Path d="M19.0703 19.0708L18.6775 18.678" opacity=".75" />
      <Path d="M5.32227 5.32178L4.92943 4.92894" opacity=".75" />
    </G>
  </Svg>
);
export const Cpu = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M10 17H14C15.4142 17 16.1213 17 16.5607 16.5607C17 16.1213 17 15.4142 17 14V10C17 8.58579 17 7.87868 16.5607 7.43934C16.1213 7 15.4142 7 14 7H10C8.58579 7 7.87868 7 7.43934 7.43934C7 7.87868 7 8.58579 7 10V14C7 15.4142 7 16.1213 7.43934 16.5607C7.87868 17 8.58579 17 10 17Z"
        opacity=".75"
      />
      <Path d="M12 20C8.22876 20 6.34315 20 5.17157 18.8284C4 17.6569 4 15.7712 4 12C4 8.22876 4 6.34315 5.17157 5.17157C6.34315 4 8.22876 4 12 4C15.7712 4 17.6569 4 18.8284 5.17157C20 6.34315 20 8.22876 20 12C20 15.7712 20 17.6569 18.8284 18.8284C17.6569 20 15.7712 20 12 20Z" />
      <Path d="M4 12H2" opacity=".75" />
      <Path d="M22 12H20" opacity=".75" />
      <Path d="M4 9H2" opacity=".75" />
      <Path d="M22 9H20" opacity=".75" />
      <Path d="M4 15H2" opacity=".75" />
      <Path d="M22 15H20" opacity=".75" />
      <Path d="M12 20L12 22" opacity=".75" />
      <Path d="M12 2L12 4" opacity=".75" />
      <Path d="M9 20L9 22" opacity=".75" />
      <Path d="M9 2L9 4" opacity=".75" />
      <Path d="M15 20L15 22" opacity=".75" />
      <Path d="M15 2L15 4" opacity=".75" />
    </G>
  </Svg>
);
export const MemoryStick = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M12 22C7.28595 22 4.92893 22 3.46447 20.5355C2 19.0711 2 16.714 2 12C2 7.28595 2 4.92893 3.46447 3.46447C4.92893 2 7.28595 2 12 2C12.3415 2 12.5122 2 12.6858 2.01515C13.4951 2.08581 14.2874 2.414 14.9097 2.93631C15.0431 3.04835 15.1668 3.17206 15.4142 3.41944L20.5806 8.58578C20.828 8.83317 20.9516 8.95687 21.0637 9.09034C21.586 9.71257 21.9142 10.5049 21.9848 11.3142C22 11.4878 22 11.6585 22 12C22 16.714 22 19.0711 20.5355 20.5355C19.0711 22 16.714 22 12 22Z" />
      <Path d="M7 6V9" opacity=".75" />
      <Path d="M10 6V9" />
      <Path d="M13 6V9" opacity=".75" />
    </G>
  </Svg>
);
export const HardDrive = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M19 17V18" opacity=".75" />
      <Path d="M16.5 17V18" opacity=".75" />
      <Path d="M14 17V18" opacity=".75" />
      <Path d="M11.5 17V18" opacity=".75" />
      <Path d="M21.8515 14.9557L19 5.11765C18.5 3.52941 17.6046 3 16.5 3H7.5C6.39543 3 5.5 3.52941 5 5.11765L2.14849 14.9557M2 17.2941C2 15.807 2 15.0635 2.33706 14.5294C2.48298 14.2982 2.67048 14.0996 2.88886 13.9451C3.39331 13.5882 4.09554 13.5882 5.5 13.5882H18.5C19.9045 13.5882 20.6067 13.5882 21.1111 13.9451C21.3295 14.0996 21.517 14.2982 21.6629 14.5294C22 15.0635 22 15.807 22 17.2941C22 18.7812 22 19.5247 21.6629 20.0589C21.517 20.2901 21.3295 20.4886 21.1111 20.6431C20.6067 21 19.9045 21 18.5 21H5.5C4.09554 21 3.39331 21 2.88886 20.6431C2.67048 20.4886 2.48298 20.2901 2.33706 20.0589C2 19.5247 2 18.7812 2 17.2941Z" />
    </G>
  </Svg>
);
export const Network = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M8.66699 15.8931C10.5079 13.9061 13.4927 13.9061 15.3337 15.8931"
        opacity=".75"
      />
      <Path
        d="M5.33301 12.295C9.01491 8.32093 14.9844 8.32093 18.6663 12.295"
        opacity=".75"
      />
      <Path
        d="M2 8.69694C7.52285 2.73579 16.4772 2.73579 22 8.69694"
        opacity=".75"
      />
      <Path strokeLinejoin="round" d="M12.0176 19.4644H12.0177" />
    </G>
  </Svg>
);
export const BellOff = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M18.7491 9.70957V9.00496C18.7491 5.13623 15.7274 2 12 2C8.27256 2 5.25087 5.13623 5.25087 9.00496V9.70957C5.25087 10.5552 5.00972 11.3818 4.5578 12.0854L3.45036 13.8095C2.43882 15.3843 3.21105 17.5249 4.97036 18.0229C9.57274 19.3257 14.4273 19.3257 19.0296 18.0229C20.789 17.5249 21.5612 15.3843 20.5496 13.8095L19.4422 12.0854C18.9903 11.3818 18.7491 10.5552 18.7491 9.70957Z" />
      <Path strokeLinejoin="round" d="M10 9H14L10 13H14" opacity=".75" />
      <Path
        d="M7.5 19C8.15503 20.7478 9.92246 22 12 22C14.0775 22 15.845 20.7478 16.5 19"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Smartphone = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path d="M12 22C8.22876 22 6.34315 22 5.17157 20.8284C4 19.6569 4 17.7712 4 14V10C4 6.22876 4 4.34315 5.17157 3.17157C6.34315 2 8.22876 2 12 2C15.7712 2 17.6569 2 18.8284 3.17157C20 4.34315 20 6.22876 20 10V14C20 17.7712 20 19.6569 18.8284 20.8284C17.6569 22 15.7712 22 12 22Z" />
      <Path d="M15 19H9" opacity=".75" />
    </G>
  </Svg>
);
export const CornerDownLeft = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path strokeLinejoin="round" d="M7 4L4 7L7 10" />
      <Path
        d="M4 7H15C16.8692 7 17.8039 7 18.5 7.40193C18.9561 7.66523 19.3348 8.04394 19.5981 8.49999C20 9.19615 20 10.1308 20 12C20 13.8692 20 14.8038 19.5981 15.5C19.3348 15.9561 18.9561 16.3348 18.5 16.5981C17.8039 17 16.8692 17 15 17H8.00001"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Brain = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path
        d="M11.7509 18.7411C11.7509 19.1376 11.5995 22.0307 7.99889 21.9999C3.49813 21.9615 0.122706 16.1829 2.5739 12.1379C1.82374 10.7124 1.1512 7.46082 4.46233 5.85823C4.42387 3.65305 6.71718 2.04124 8.74963 2.00097C10.1826 1.97257 11.7509 3.20919 11.7509 4.60213V18.7411Z"
        opacity=".75"
      />
      <Path d="M9.3465 10.1999C7.98322 10.7054 6.5361 10.0275 6.11426 8.68582" />
      <Path d="M8.45587 17.2585C7.0926 17.764 5.64547 17.0861 5.22363 15.7444" />
      <Path d="M11.7511 18.7411C11.7511 19.1376 11.9025 22.0307 15.5031 21.9999C20.0038 21.9615 23.3792 16.1829 20.928 12.1379C21.6782 10.7124 22.3507 7.46082 19.0396 5.85823C19.0781 3.65305 16.7848 2.04124 14.7523 2.00097C13.3194 1.97257 11.7511 3.20919 11.7511 4.60213V18.7411Z" />
      <Path
        d="M14.1553 10.1999C15.5186 10.7054 16.9657 10.0275 17.3875 8.68582"
        opacity=".75"
      />
      <Path
        d="M15.0459 17.2585C16.4092 17.764 17.8563 17.0861 18.2781 15.7444"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Maximize = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path strokeLinejoin="round" d="M12 12L17 7M17 10.75V7H13.25" />
      <Path strokeLinejoin="round" d="M12 12L7 17M7 13.25V17H10.75" />
      <Path
        d="M12 22C7.28595 22 4.92893 22 3.46447 20.5355C2 19.0711 2 16.714 2 12C2 7.28595 2 4.92893 3.46447 3.46447C4.92893 2 7.28595 2 12 2C16.714 2 19.0711 2 20.5355 3.46447C22 4.92893 22 7.28595 22 12C22 16.714 22 19.0711 20.5355 20.5355C19.0711 22 16.714 22 12 22Z"
        opacity=".75"
      />
    </G>
  </Svg>
);
export const Minimize = ({ size, color }: Props) => (
  <Svg
    viewBox="0 0 24 24"
    fill="none"
    width={size}
    height={size}
    accessible={false}
  >
    <G fill="none" stroke={color} strokeLinecap="round" strokeWidth="1.5">
      <Path strokeLinejoin="round" d="M20 4L14 10M14 6.25V10H17.75" />
      <Path strokeLinejoin="round" d="M4 20L10 14M10 17.75V14H6.25" />
      <Path
        d="M12 22C7.28595 22 4.92893 22 3.46447 20.5355C2 19.0711 2 16.714 2 12C2 7.28595 2 4.92893 3.46447 3.46447C4.92893 2 7.28595 2 12 2C16.714 2 19.0711 2 20.5355 3.46447C22 4.92893 22 7.28595 22 12C22 16.714 22 19.0711 20.5355 20.5355C19.0711 22 16.714 22 12 22Z"
        opacity=".75"
      />
    </G>
  </Svg>
);
