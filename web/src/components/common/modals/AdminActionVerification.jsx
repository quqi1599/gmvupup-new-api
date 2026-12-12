import React, { useCallback, useEffect, useRef } from 'react';
import { useTranslation } from 'react-i18next';
import { API } from '../../../helpers';
import { useSecureVerification } from '../../../hooks/common/useSecureVerification';
import SecureVerificationModal from './SecureVerificationModal';

// Keep the original caller pending until this exact request is approved or
// cancelled. No request body, challenge, or password is persisted by the UI.
export default function AdminActionVerification() {
  const { t } = useTranslation();
  const pending = useRef(null);
  const {
    isModalVisible,
    verificationState,
    verificationMethods,
    startVerification,
    executeVerification,
    cancelVerification,
    setVerificationCode,
    switchVerificationMethod,
  } = useSecureVerification({ eager: false });

  const cancel = useCallback(() => {
    pending.current?.({ data: { success: false, message: t('操作已取消') } });
    pending.current = null;
    cancelVerification();
  }, [cancelVerification, t]);

  useEffect(() => {
    const instance = API;
    const interceptor = instance.interceptors.response.use(
      undefined,
      (error) => {
        const { response, config } = error;
        if (
          response?.status !== 403 ||
          response.data?.code !== 'USER_ACTION_VERIFICATION_REQUIRED' ||
          !response.data.challenge ||
          !config?.url?.startsWith('/api/user/') ||
          config.actionRetried
        ) {
          return Promise.reject(error);
        }

        return new Promise((resolve) => {
          if (pending.current) {
            resolve({ data: { success: false, message: t('需要安全验证') } });
            return;
          }
          pending.current = resolve;
          const retry = async () => {
            if (pending.current !== resolve) return;
            try {
              const result = await instance.request({
                ...config,
                actionRetried: true,
              });
              resolve(result);
            } catch (retryError) {
              resolve({
                data: {
                  success: false,
                  message: retryError.response?.data?.message || t('操作失败'),
                },
              });
            } finally {
              pending.current = null;
            }
          };
          startVerification(retry, {
            allowPassword: true,
            challenge: response.data.challenge,
            title: t('安全验证'),
            description: t('为了保护账户安全，请验证您的身份。'),
          })
            .then((started) => {
              if (!started && pending.current === resolve) cancel();
            })
            .catch(cancel);
        });
      },
    );
    return () => {
      instance.interceptors.response.eject(interceptor);
      if (pending.current) cancel();
    };
  }, [cancel, startVerification, t]);

  return (
    <SecureVerificationModal
      visible={isModalVisible}
      verificationState={verificationState}
      verificationMethods={verificationMethods}
      onVerify={(...args) => executeVerification(...args).catch(() => {})}
      onCancel={cancel}
      onCodeChange={setVerificationCode}
      onMethodSwitch={switchVerificationMethod}
      title={verificationState.title}
      description={verificationState.description}
    />
  );
}
