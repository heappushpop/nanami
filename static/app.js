const input = document.querySelector("input[autofocus]");

if (input !== null) {
    input.select();
}

const clients = document.querySelectorAll(".client");

async function online() {
    let response = await fetch("/api/online");

    if (!response.ok) {
        return;
    }

    response = await response.json();

    const emails = new Set(response.emails);

    clients.forEach(client => {
        if (emails.has(client.dataset.email)) {
            client.classList.add("client--online");
        } else {
            client.classList.remove("client--online");
        }
    });
}

if (clients.length > 0) {
    clients.forEach(client => {
        const copyButton = client.querySelector(".client__copy");

        copyButton.addEventListener("click", async event => {
            await navigator.clipboard.writeText(client.dataset.link);
        });

        const deleteButton = client.querySelector(".client__delete");

        deleteButton.addEventListener("click", event => {
            const deleteModal = document.querySelector("#delete-modal");

            deleteModal.querySelector('input[name="email"]').value = client.dataset.email;
        });
    });

    await online();

    setInterval(async () => {
        await online();
    }, 3000)
}
