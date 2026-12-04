import { toast as sonnerToast } from "sonner"

// 统一封装 sonner，业务代码只依赖这几个方法。
export const toast = {
  success: (message: string) => sonnerToast.success(message),
  error: (message: string) => sonnerToast.error(message),
  info: (message: string) => sonnerToast.info(message),
  warning: (message: string) => sonnerToast.warning(message),
  message: (message: string) => sonnerToast(message),
}
