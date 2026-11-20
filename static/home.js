const clients = document.querySelectorAll(".client");
const deleteModal = document.querySelector("#delete-modal");

clients.forEach(client => {
    const copyButton = client.querySelector(".client__copy");

    copyButton.addEventListener("click", async event => {
        await navigator.clipboard.writeText(client.dataset.link);
    });

    const deleteButton = client.querySelector(".client__delete");

    deleteButton.addEventListener("click", event => {
        deleteModal.querySelector('input[name="email"]').value = client.dataset.email;
    });
});

async function online() {
    try {
        const response = await fetch("/online");

        if (!response.ok) {
            throw new Error(`fetch failed with status code ${response.status}`);
        }

        const json = await response.json();
        const emails = new Set(json.emails);

        clients.forEach(client => {
            if (emails.has(client.dataset.email)) {
                client.classList.add("client--online");
            } else {
                client.classList.remove("client--online");
            }
        });
    } catch (error) {
        console.error(error.message);
    }
}

await online();

setInterval(async () => {
    await online();
}, 3000)

const deleteForm = deleteModal.querySelector("form");

deleteForm.addEventListener("submit", async event => {
    event.preventDefault();

    try {
        const response = await fetch(event.currentTarget.action, {
            body: new FormData(event.currentTarget),
            method: "DELETE"
        });

        if (!response.ok) {
            throw new Error(`fetch failed with status code ${response.status}`);
        }

        window.location.reload();
        window.scrollTo({
            top: 0
        });
    } catch (error) {
        console.error(error.message);
    }
});
