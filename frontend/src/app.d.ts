// See https://kit.svelte.dev/docs/types#app
// for information about these interfaces
declare global {
	namespace App {
		// interface Error {}
		// interface Locals {}
		// interface PageData {}
		// interface PageState {}
		// interface Platform {}
	}

	interface Window {
		Telegram?: {
			WebApp?: {
				initData: string;
				ready: () => void;
				expand: () => void;
				close?: () => void;
				showAlert: (message: string) => void;
				backgroundColor: string;
				textColor: string;
			};
		};
	}
}

export {};